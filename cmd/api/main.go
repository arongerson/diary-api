package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"diary-api/internal/platform/config"
	"diary-api/internal/platform/database"
	"diary-api/internal/platform/httpserver"
	platformmiddleware "diary-api/internal/platform/middleware"
	"diary-api/internal/platform/notification"
	"diary-api/internal/platform/security"
	"diary-api/internal/platform/storage"

	"diary-api/internal/modules/diary"
	"diary-api/internal/modules/identity"
	identityrepo "diary-api/internal/modules/identity/repository"
	"diary-api/internal/modules/media"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	mediadomain "diary-api/internal/modules/media/domain"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	if err := run(); err != nil {
		slog.Error("Application failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	db, err := database.New(ctx, cfg.Database)
	if err != nil {
		return fmt.Errorf("initialize database: %w", err)
	}
	defer db.Close()

	if key, err := hex.DecodeString(os.Getenv("RECOVERY_CODE_SECRET")); err != nil || len(key) != 32 {
		return fmt.Errorf("RECOVERY_CODE_SECRET must contain 32 hex-encoded bytes")
	}
	slog.Info("Database connection established")

	router := chi.NewRouter()

	router.Use(middleware.RequestID)
	router.Use(platformmiddleware.RequestLog)
	httpSecurity, err := config.LoadHTTPSecurityConfig(cfg.App.Environment)
	if err != nil {
		return err
	}
	router.Use(platformmiddleware.SecurityHeaders)
	router.Use(middleware.Recoverer)
	router.Use(platformmiddleware.ClientIP(httpSecurity.TrustedProxies))
	router.Use(platformmiddleware.TransferDeadlines)
	router.Use(platformmiddleware.NewRateLimiter(300, time.Minute, 20000).Middleware(false))
	router.Use(platformmiddleware.CORS(httpSecurity.Origins))
	router.Use(platformmiddleware.RequestLimit)

	tokenManager, err := security.NewTokenManager(
		cfg.Auth.JWTSecret,
		cfg.Auth.JWTIssuer,
		cfg.Auth.JWTAudience,
		cfg.Auth.AccessTokenTTL,
	)

	if err != nil {
		return fmt.Errorf("initialize token manager: %w", err)
	}

	identityModule, err := identity.NewModule(
		db,
		tokenManager,
		cfg.Auth.RefreshTokenTTL,
	)

	if err != nil {
		return fmt.Errorf(
			"initialize identity module: %w",
			err,
		)
	}

	diaryModule := diary.NewModule(
		db,
		identityModule.AuthenticationMiddleware(),
	)

	mediaConfig, err := config.LoadMediaConfig()

	if err != nil {
		return err
	}

	verificationConfig, err := config.LoadVerificationConfig()

	if err != nil {
		return fmt.Errorf(
			"load verification configuration: %w",
			err,
		)
	}

	codeManager, err := security.NewVerificationCodeManager(
		verificationConfig.CodeSecret,
	)

	if err != nil {
		return fmt.Errorf(
			"initialize verification codes: %w",
			err,
		)
	}

	if cfg.App.Environment != "development" && (verificationConfig.SMTPTLSMode == "none" || verificationConfig.SMTPUsername == "") {
		return fmt.Errorf("non-development SMTP requires TLS and authentication")
	}
	emailSender, err := notification.NewSecureSMTPSender(
		verificationConfig.SMTPHost,
		verificationConfig.SMTPPort,
		verificationConfig.SMTPFrom,
		verificationConfig.SMTPTLSMode, verificationConfig.SMTPUsername, verificationConfig.SMTPPassword,
	)

	if err != nil {
		return fmt.Errorf(
			"initialize email sender: %w",
			err,
		)
	}

	if err := identityModule.ConfigurePasswordManagement(
		codeManager,
		emailSender,
	); err != nil {

		return fmt.Errorf(
			"configure password management: %w",
			err,
		)
	}

	totpConfig, err := config.LoadTOTPConfig()

	if err != nil {
		return fmt.Errorf(
			"load TOTP configuration: %w",
			err,
		)
	}

	secretCipher, err := security.NewSecretCipher(
		totpConfig.EncryptionKey,
	)

	if err != nil {
		return fmt.Errorf(
			"initialize secret cipher: %w",
			err,
		)
	}

	totpManager, err := security.NewTOTPManager(
		totpConfig.Issuer,
	)

	if err != nil {
		return fmt.Errorf(
			"initialize TOTP manager: %w",
			err,
		)
	}

	if err := identityModule.ConfigureTOTP(
		secretCipher,
		totpManager,
	); err != nil {

		return fmt.Errorf(
			"configure TOTP: %w",
			err,
		)
	}

	mediaStorage, err := storage.NewLocalStorage(
		mediaConfig.StorageRoot,
	)

	if err != nil {
		return err
	}

	scannerAddress := os.Getenv("MEDIA_CLAMAV_ADDRESS")
	if scannerAddress == "" && cfg.App.Environment != "development" {
		return fmt.Errorf("MEDIA_CLAMAV_ADDRESS is required outside development")
	}
	if scannerAddress != "" {
		mediaStorage.WithScanner(storage.ClamScanner{Address: scannerAddress, Timeout: 3 * time.Minute})
	} else {
		slog.Warn("Malware scanning disabled in development")
	}

	mediaLimits := mediadomain.AttachmentLimits{
		MaxPhotoSize:    mediaConfig.MaxPhotoSize,
		MaxVideoSize:    mediaConfig.MaxVideoSize,
		MaxDocumentSize: mediaConfig.MaxDocumentSize,
	}

	mediaModule := media.NewModule(
		db,
		mediaStorage,
		mediaLimits,
		identityModule.AuthenticationMiddleware(),
	)

	router.Route("/api/v1", func(r chi.Router) {
		r.Get("/health", healthHandler)

		r.Get(
			"/ready",
			httpserver.ReadinessHandler(db),
		)

		identityModule.RegisterRoutes(r)
		diaryModule.RegisterRoutes(r)
		mediaModule.RegisterRoutes(r)
	})

	server := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.App.Port),
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Minute,
		WriteTimeout:      10 * time.Minute,
		MaxHeaderBytes:    32 * 1024,
		IdleTimeout:       60 * time.Second,
	}

	cleanupCtx, cancelCleanup := context.WithCancel(ctx)
	cleanupDone := make(chan struct{})
	go func() { defer close(cleanupDone); identityrepo.RunAuthCleanup(cleanupCtx, db) }()
	defer func() { cancelCleanup(); <-cleanupDone }()
	serverErrors := make(chan error, 1)

	go func() {
		slog.Info(
			"Starting HTTP server",
			"address", server.Addr,
			"environment", cfg.App.Environment,
		)

		serverErrors <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}

	case <-ctx.Done():
		slog.Info("Shutting down HTTP server")

		shutdownCtx, cancel := context.WithTimeout(
			context.Background(),
			10*time.Second,
		)
		defer cancel()

		if err := server.Shutdown(shutdownCtx); err != nil {
			server.Close()
			return fmt.Errorf("shutdown server: %w", err)
		}
	}

	slog.Info("Application stopped")

	return nil
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	json.NewEncoder(w).Encode(map[string]string{
		"status": "UP",
	})
}
