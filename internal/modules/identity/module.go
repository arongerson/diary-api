package identity

import (
	"database/sql"
	"fmt"
	"net/http"
	"time"

	"diary-api/internal/modules/identity/handler"
	"diary-api/internal/modules/identity/repository"
	"diary-api/internal/modules/identity/service"
	"diary-api/internal/platform/middleware"
	"diary-api/internal/platform/notification"
	"diary-api/internal/platform/security"

	"github.com/go-chi/chi/v5"
)

type Module struct {
	accountService           *service.AccountService
	noticeSender             notification.EmailSender
	authHandler              *handler.AuthHandler
	loginHandler             *handler.LoginHandler
	userHandler              *handler.UserHandler
	tokenManager             *security.TokenManager
	refreshHandler           *handler.RefreshHandler
	sessionHandler           *handler.SessionHandler
	accountHandler           *handler.AccountHandler
	passwordHandler          *handler.PasswordHandler
	emailVerificationHandler *handler.EmailVerificationHandler
	totpHandler              *handler.TOTPHandler
	loginService             *service.LoginService
	loginChallengeHandler    *handler.LoginChallengeHandler
	refreshTokenTTL          time.Duration
	userRepository           *repository.UserRepository
	db                       *sql.DB
	sessionValidator         middleware.SessionValidator
}

func NewModule(
	db *sql.DB,
	tokenManager *security.TokenManager,
	refreshTokenTTL time.Duration,
) (*Module, error) {
	userRepository := repository.NewUserRepository(db)

	passwordHasher := security.NewPasswordHasher()

	sessionRepository := repository.NewSessionRepository(db)

	refreshTokenManager := security.NewRefreshTokenManager()

	sessionManagementService :=
		service.NewSessionManagementService(
			sessionRepository,
		)

	sessionService, err := service.NewSessionService(
		sessionRepository,
		refreshTokenManager,
		refreshTokenTTL,
	)

	refreshService := service.NewRefreshService(
		sessionRepository,
		refreshTokenManager,
		tokenManager,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"initialize session service: %w",
			err,
		)
	}

	authService := service.NewAuthService(
		userRepository,
		passwordHasher,
	)

	loginService, err := service.NewLoginService(
		userRepository,
		passwordHasher,
		tokenManager,
		sessionService,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"initialize login service: %w",
			err,
		)
	}

	userService := service.NewUserService(
		userRepository,
	)

	accountService := service.NewAccountService(
		userRepository,
		passwordHasher,
	)

	return &Module{
		db:             db,
		accountService: accountService,
		authHandler: handler.NewAuthHandler(
			authService,
		),
		loginHandler: handler.NewLoginHandler(
			loginService,
		),
		userHandler: handler.NewUserHandler(
			userService,
		),
		accountHandler: handler.NewAccountHandler(
			accountService,
		),
		refreshHandler: handler.NewRefreshHandler(
			refreshService,
		),
		sessionHandler: handler.NewSessionHandler(
			sessionManagementService,
		),
		loginService:     loginService,
		refreshTokenTTL:  refreshTokenTTL,
		sessionValidator: sessionRepository,
		userRepository:   userRepository,
		tokenManager:     tokenManager,
	}, nil
}

func (m *Module) RegisterRoutes(
	router chi.Router,
) {
	authenticate := middleware.Authenticate(
		m.tokenManager,
		m.sessionValidator,
	)

	registerLimit := middleware.NewRateLimiter(5, time.Hour, 20000).Middleware(false)
	loginLimit := middleware.NewRateLimiter(20, time.Minute, 20000).Middleware(false)
	refreshLimit := middleware.NewRateLimiter(30, time.Minute, 20000).Middleware(false)
	forgotLimit := middleware.NewRateLimiter(10, time.Hour, 20000).Middleware(false)
	resetLimit := middleware.NewRateLimiter(10, time.Minute, 20000).Middleware(false)
	challengeLimit := middleware.NewRateLimiter(20, time.Minute, 20000).Middleware(false)
	sensitiveLimit := middleware.NewRateLimiter(10, time.Minute, 20000).Middleware(true)
	router.Route("/auth", func(r chi.Router) {
		r.With(registerLimit).Post(
			"/register",
			m.authHandler.Register,
		)

		r.With(loginLimit).Post(
			"/login",
			m.loginHandler.Login,
		)

		if m.loginChallengeHandler != nil {

			r.With(challengeLimit).Post(
				"/login/2fa",
				m.loginChallengeHandler.Verify,
			)
		}

		r.With(refreshLimit).Post(
			"/refresh",
			m.refreshHandler.Refresh,
		)

		r.With(authenticate).Post(
			"/logout",
			m.sessionHandler.Logout,
		)

		r.With(authenticate).Post(
			"/logout-all",
			m.sessionHandler.LogoutAll,
		)

		if m.passwordHandler != nil {

			r.With(forgotLimit).Post(
				"/forgot-password",
				m.passwordHandler.ForgotPassword,
			)

			r.With(resetLimit).Post(
				"/reset-password",
				m.passwordHandler.ResetPassword,
			)
		}

		if m.emailVerificationHandler != nil {

			r.With(authenticate, sensitiveLimit).Post(
				"/request-email-verification",
				m.emailVerificationHandler.RequestVerification,
			)

			r.With(authenticate, sensitiveLimit).Post(
				"/verify-email",
				m.emailVerificationHandler.VerifyEmail,
			)
		}
	})

	router.Route("/users", func(r chi.Router) {
		r.Use(authenticate)

		if m.totpHandler != nil &&
			m.loginChallengeHandler != nil {

			r.With(sensitiveLimit).Post(
				"/me/2fa/setup",
				m.totpHandler.Setup,
			)

			r.With(sensitiveLimit).Post(
				"/me/2fa/enable",
				m.totpHandler.Enable,
			)

			r.With(sensitiveLimit).Post(
				"/me/2fa/disable",
				m.totpHandler.Disable,
			)

			r.Get(
				"/me/2fa/recovery-codes",
				m.totpHandler.CountRecoveryCodes,
			)

			r.With(sensitiveLimit).Post(
				"/me/2fa/recovery-codes/regenerate",
				m.totpHandler.RegenerateRecoveryCodes,
			)
		}

		r.Get(
			"/me",
			m.userHandler.GetProfile,
		)

		r.With(sensitiveLimit).Patch(
			"/me",
			m.accountHandler.UpdateProfile,
		)

		r.With(sensitiveLimit).Delete(
			"/me",
			m.accountHandler.DeleteAccount,
		)

		r.Get(
			"/me/sessions",
			m.sessionHandler.ListSessions,
		)

		r.Delete(
			"/me/sessions/{id}",
			m.sessionHandler.RevokeSession,
		)

		if m.passwordHandler != nil {

			r.With(sensitiveLimit).Put(
				"/me/password",
				m.passwordHandler.ChangePassword,
			)
		}
	})
}

func (m *Module) AuthenticationMiddleware() func(http.Handler) http.Handler {
	return middleware.Authenticate(
		m.tokenManager,
		m.sessionValidator,
	)
}

func (m *Module) ConfigurePasswordManagement(
	codes *security.VerificationCodeManager,
	emailSender notification.EmailSender,
) error {

	if m.db == nil {
		return fmt.Errorf(
			"password management requires a database connection",
		)
	}

	if codes == nil || emailSender == nil {
		return fmt.Errorf(
			"password management dependencies are required",
		)
	}

	userRepository := m.userRepository

	m.noticeSender = emailSender
	m.accountService.ConfigureSecurityNotices(emailSender)
	passwordService := service.NewPasswordService(
		userRepository,
		security.NewPasswordHasher(),
		codes,
		emailSender,
	)

	m.passwordHandler = handler.NewPasswordHandler(
		passwordService,
	)

	emailVerificationService :=
		service.NewEmailVerificationService(
			userRepository,
			codes,
			emailSender,
		)

	m.emailVerificationHandler =
		handler.NewEmailVerificationHandler(
			emailVerificationService,
		)

	return nil
}

func (m *Module) ConfigureTOTP(
	cipher *security.SecretCipher,
	totp *security.TOTPManager,
) error {

	if m.db == nil || m.loginService == nil {
		return fmt.Errorf(
			"identity module is not initialized",
		)
	}

	if cipher == nil || totp == nil {
		return fmt.Errorf(
			"TOTP dependencies are required",
		)
	}

	userRepository := m.userRepository

	userRepository.ConfigureSensitiveOperations(
		repository.NewSensitiveOperationGuard(
			cipher,
			totp,
		),
	)

	totpRepository := repository.NewTOTPRepository(
		m.db,
		cipher,
		totp,
	)

	totpService := service.NewTOTPService(
		userRepository,
		totpRepository,
		security.NewPasswordHasher(),
		cipher,
		totp,
	)

	challengeService :=
		service.NewLoginChallengeService(
			totpRepository,
			security.NewRefreshTokenManager(),
			m.tokenManager,
			m.refreshTokenTTL,
		)

	totpService.ConfigureSecurityNotices(m.noticeSender)
	challengeService.ConfigureSecurityNotices(m.noticeSender)
	m.loginService.ConfigureChallenges(
		challengeService,
	)

	m.totpHandler = handler.NewTOTPHandler(
		totpService,
	)

	m.loginChallengeHandler =
		handler.NewLoginChallengeHandler(
			challengeService,
		)

	return nil
}
