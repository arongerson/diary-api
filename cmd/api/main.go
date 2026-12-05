package main

import (
	"context"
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
	"diary-api/internal/platform/security"
	"diary-api/internal/platform/storage"

	"diary-api/internal/modules/diary"
	"diary-api/internal/modules/identity"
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

	slog.Info("Database connection established")

	router := chi.NewRouter()

	router.Use(middleware.RequestID)
	router.Use(middleware.Recoverer)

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

	diaryModule := diary.NewModule(
		db,
		identityModule.AuthenticationMiddleware(),
	)

	mediaConfig, err := config.LoadMediaConfig()

	if err != nil {
		return err
	}

	mediaStorage, err := storage.NewLocalStorage(
		mediaConfig.StorageRoot,
	)

	if err != nil {
		return err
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

	if err != nil {
		return fmt.Errorf("initialize identity module: %w", err)
	}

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
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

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
