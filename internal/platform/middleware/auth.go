package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"diary-api/internal/platform/response"
	"diary-api/internal/platform/security"
)

type AccessTokenValidator interface {
	ValidateAccessToken(
		token string,
	) (security.AuthenticatedIdentity, error)
}

type SessionValidator interface {
	IsActive(
		ctx context.Context,
		userID int64,
		familyID int64,
	) (bool, error)
}

func Authenticate(
	validator AccessTokenValidator,
	sessions SessionValidator,
) func(http.Handler) http.Handler {

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				headers := r.Header.Values(
					"Authorization",
				)

				if len(headers) != 1 {
					unauthorized(w)
					return
				}

				parts := strings.Fields(headers[0])

				if len(parts) != 2 ||
					!strings.EqualFold(parts[0], "Bearer") {
					unauthorized(w)
					return
				}

				identity, err := validator.ValidateAccessToken(
					parts[1],
				)

				if err != nil ||
					identity.UserID <= 0 ||
					identity.SessionID <= 0 {
					unauthorized(w)
					return
				}

				active, err := sessions.IsActive(
					r.Context(),
					identity.UserID,
					identity.SessionID,
				)

				if err != nil {
					slog.Error(
						"session validation failed",
						"error", err,
					)

					w.Header().Set(
						"Cache-Control",
						"no-store",
					)

					response.Error(
						w,
						http.StatusServiceUnavailable,
						"SERVICE_UNAVAILABLE",
						"Authentication service unavailable",
						nil,
					)

					return
				}

				if !active {
					unauthorized(w)
					return
				}

				ctx := security.WithIdentity(
					r.Context(),
					identity,
				)

				next.ServeHTTP(
					w,
					r.WithContext(ctx),
				)
			},
		)
	}
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set(
		"WWW-Authenticate",
		`Bearer realm="diary-api"`,
	)

	w.Header().Set(
		"Cache-Control",
		"no-store",
	)

	response.Error(
		w,
		http.StatusUnauthorized,
		"UNAUTHORIZED",
		"Authentication required or invalid session",
		nil,
	)
}
