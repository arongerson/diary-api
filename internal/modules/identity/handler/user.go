package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/modules/identity/dto"
	"diary-api/internal/platform/response"
	"diary-api/internal/platform/security"
)

type UserService interface {
	GetProfile(
		ctx context.Context,
		userID int64,
	) (*domain.User, error)
}

type UserHandler struct {
	service UserService
}

func NewUserHandler(
	service UserService,
) *UserHandler {
	return &UserHandler{
		service: service,
	}
}

func (h *UserHandler) GetProfile(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set(
		"Cache-Control",
		"no-store",
	)

	userID, ok := security.UserIDFromContext(
		r.Context(),
	)

	if !ok {
		writeProfileUnauthorized(w)
		return
	}

	user, err := h.service.GetProfile(
		r.Context(),
		userID,
	)

	if err != nil {
		switch {
		case errors.Is(err, domain.ErrUserNotFound),
			errors.Is(err, domain.ErrAccountLocked),
			errors.Is(err, domain.ErrInvalidCredentials):

			writeProfileUnauthorized(w)

		default:
			slog.Error(
				"retrieve user profile failed",
				"userID", userID,
				"error", err,
			)

			response.Error(
				w,
				http.StatusInternalServerError,
				"INTERNAL_ERROR",
				"An unexpected error occurred",
				nil,
			)
		}

		return
	}

	profile := dto.ProfileResponse{
		ID:               user.ID,
		Username:         user.Username,
		Email:            user.Email,
		PhoneNumber:      user.PhoneNumber,
		EmailVerified:    user.EmailVerified,
		PhoneVerified:    user.PhoneVerified,
		TwoFactorEnabled: user.TwoFactorEnabled,
		LastLoginAt:      user.LastLoginAt,
		CreatedAt:        user.CreatedAt,
		UpdatedAt:        user.UpdatedAt,
	}

	response.Success(
		w,
		http.StatusOK,
		profile,
	)
}

func writeProfileUnauthorized(
	w http.ResponseWriter,
) {
	w.Header().Set(
		"WWW-Authenticate",
		`Bearer realm="diary-api"`,
	)

	response.Error(
		w,
		http.StatusUnauthorized,
		"UNAUTHORIZED",
		"Authentication required or account unavailable",
		nil,
	)
}
