package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/modules/identity/dto"
	"diary-api/internal/platform/response"
	"diary-api/internal/platform/security"

	"github.com/go-chi/chi/v5"
)

type SessionManager interface {
	Logout(context.Context, int64, int64) error
	LogoutAll(context.Context, int64) error

	ListSessions(
		context.Context,
		int64,
	) ([]domain.SessionInfo, error)

	RevokeSession(
		context.Context,
		int64,
		int64,
	) error
}

type SessionHandler struct {
	service SessionManager
}

func NewSessionHandler(
	service SessionManager,
) *SessionHandler {
	return &SessionHandler{
		service: service,
	}
}

func (h *SessionHandler) Logout(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	identity, ok := security.IdentityFromContext(
		r.Context(),
	)

	if !ok {
		writeProfileUnauthorized(w)
		return
	}

	err := h.service.Logout(
		r.Context(),
		identity.UserID,
		identity.SessionID,
	)

	if err != nil {
		writeSessionError(w, err)
		return
	}

	if usesCookieAuth(r) {
		clearRefreshCookie(w)
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *SessionHandler) LogoutAll(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	identity, ok := security.IdentityFromContext(
		r.Context(),
	)

	if !ok {
		writeProfileUnauthorized(w)
		return
	}

	err := h.service.LogoutAll(
		r.Context(),
		identity.UserID,
	)

	if err != nil {
		writeSessionError(w, err)
		return
	}

	if usesCookieAuth(r) {
		clearRefreshCookie(w)
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *SessionHandler) ListSessions(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	identity, ok := security.IdentityFromContext(
		r.Context(),
	)

	if !ok {
		writeProfileUnauthorized(w)
		return
	}

	sessions, err := h.service.ListSessions(
		r.Context(),
		identity.UserID,
	)

	if err != nil {
		writeSessionError(w, err)
		return
	}

	result := make(
		[]dto.SessionResponse,
		0,
		len(sessions),
	)

	for _, session := range sessions {
		result = append(
			result,
			dto.SessionResponse{
				ID:              session.ID,
				UserAgent:       session.UserAgent,
				IPAddress:       session.IPAddress,
				CreatedAt:       session.CreatedAt,
				ExpiresAt:       session.ExpiresAt,
				LastRefreshedAt: session.LastRefreshedAt,
				Current: session.ID ==
					identity.SessionID,
			},
		)
	}

	response.Success(
		w,
		http.StatusOK,
		result,
	)
}

func (h *SessionHandler) RevokeSession(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	identity, ok := security.IdentityFromContext(
		r.Context(),
	)

	if !ok {
		writeProfileUnauthorized(w)
		return
	}

	familyID, err := strconv.ParseInt(
		chi.URLParam(r, "id"),
		10,
		64,
	)

	if err != nil || familyID <= 0 {
		response.Error(
			w,
			http.StatusBadRequest,
			"INVALID_SESSION_ID",
			"Invalid session ID",
			nil,
		)

		return
	}

	err = h.service.RevokeSession(
		r.Context(),
		identity.UserID,
		familyID,
	)

	if err != nil {
		writeSessionError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func writeSessionError(
	w http.ResponseWriter,
	err error,
) {
	switch {
	case errors.Is(err, domain.ErrInvalidCredentials):
		writeProfileUnauthorized(w)

	case errors.Is(err, domain.ErrSessionNotFound):
		response.Error(
			w,
			http.StatusNotFound,
			"SESSION_NOT_FOUND",
			"Session not found",
			nil,
		)

	default:
		slog.Error(
			"session management failed",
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
}
