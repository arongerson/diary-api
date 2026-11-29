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
	"diary-api/internal/platform/security"

	"github.com/go-chi/chi/v5"
)

type Module struct {
	authHandler      *handler.AuthHandler
	loginHandler     *handler.LoginHandler
	userHandler      *handler.UserHandler
	tokenManager     *security.TokenManager
	refreshHandler   *handler.RefreshHandler
	sessionHandler   *handler.SessionHandler
	sessionValidator middleware.SessionValidator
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

	return &Module{
		authHandler: handler.NewAuthHandler(
			authService,
		),
		loginHandler: handler.NewLoginHandler(
			loginService,
		),
		userHandler: handler.NewUserHandler(
			userService,
		),
		refreshHandler: handler.NewRefreshHandler(
			refreshService,
		),
		sessionHandler: handler.NewSessionHandler(
			sessionManagementService,
		),
		sessionValidator: sessionRepository,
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

	router.Route("/auth", func(r chi.Router) {
		r.Post(
			"/register",
			m.authHandler.Register,
		)

		r.Post(
			"/login",
			m.loginHandler.Login,
		)

		r.Post(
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
	})

	router.Route("/users", func(r chi.Router) {
		r.Use(authenticate)

		r.Get(
			"/me",
			m.userHandler.GetProfile,
		)

		r.Get(
			"/me/sessions",
			m.sessionHandler.ListSessions,
		)

		r.Delete(
			"/me/sessions/{id}",
			m.sessionHandler.RevokeSession,
		)
	})
}

func (m *Module) AuthenticationMiddleware() func(http.Handler) http.Handler {
	return middleware.Authenticate(
		m.tokenManager,
		m.sessionValidator,
	)
}
