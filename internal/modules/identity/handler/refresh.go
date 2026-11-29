package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/modules/identity/dto"
	"diary-api/internal/modules/identity/service"
	"diary-api/internal/platform/response"
)

type RefreshService interface {
	Refresh(
		ctx context.Context,
		token string,
	) (*service.RefreshResult, error)
}

type RefreshHandler struct {
	service RefreshService
}

func NewRefreshHandler(
	service RefreshService,
) *RefreshHandler {
	return &RefreshHandler{
		service: service,
	}
}

func (h *RefreshHandler) Refresh(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	r.Body = http.MaxBytesReader(
		w,
		r.Body,
		4096,
	)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var req dto.RefreshRequest

	if err := decoder.Decode(&req); err != nil {
		writeDecodeError(w, err)
		return
	}

	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			err = errors.New("multiple JSON values")
		}

		writeDecodeError(w, err)
		return
	}

	if len(req.RefreshToken) != 43 {
		writeRefreshUnauthorized(w)
		return
	}

	result, err := h.service.Refresh(
		r.Context(),
		req.RefreshToken,
	)

	if err != nil {
		switch {
		case errors.Is(err, domain.ErrRefreshTokenReplay):
			slog.Warn("refresh token replay detected")
			writeRefreshUnauthorized(w)

		case errors.Is(err, domain.ErrInvalidRefreshToken):
			writeRefreshUnauthorized(w)

		default:
			slog.Error(
				"refresh operation failed",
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

	response.Success(
		w,
		http.StatusOK,
		dto.RefreshResponse{
			AccessToken:  result.AccessToken,
			RefreshToken: result.RefreshToken,
			TokenType:    "Bearer",
			ExpiresIn:    result.ExpiresIn,
		},
	)
}

func writeRefreshUnauthorized(w http.ResponseWriter) {
	response.Error(
		w,
		http.StatusUnauthorized,
		"INVALID_REFRESH_TOKEN",
		"Invalid or expired refresh token",
		nil,
	)
}
