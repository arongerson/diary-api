package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/dto"
	"diary-api/internal/modules/diary/service"
	"diary-api/internal/platform/response"
	"diary-api/internal/platform/security"

	"github.com/go-chi/chi/v5"
)

type AccessGrantService interface {
	Grant(
		ctx context.Context,
		input service.GrantAccessInput,
	) (*domain.DiaryAccess, error)
}

type AccessHandler struct {
	service AccessGrantService
}

func NewAccessHandler(
	service AccessGrantService,
) *AccessHandler {
	return &AccessHandler{
		service: service,
	}
}

func (h *AccessHandler) Grant(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	actorID, ok := security.UserIDFromContext(
		r.Context(),
	)

	if !ok || actorID <= 0 {
		writeAccessError(
			w,
			domain.ErrInvalidOwner,
		)

		return
	}

	diaryID, err := strconv.ParseInt(
		chi.URLParam(r, "id"),
		10,
		64,
	)

	if err != nil || diaryID <= 0 {
		writeAccessError(
			w,
			domain.ErrInvalidDiaryID,
		)

		return
	}

	r.Body = http.MaxBytesReader(
		w,
		r.Body,
		4*1024,
	)

	decoder := json.NewDecoder(r.Body)

	decoder.DisallowUnknownFields()

	var request *dto.GrantAccessRequest

	if err := decoder.Decode(&request); err != nil {
		writeAccessDecodeError(w, err)
		return
	}

	if request == nil {
		writeAccessError(
			w,
			domain.ErrInvalidAccessGrant,
		)

		return
	}

	// Reject multiple JSON values.

	if err := decoder.Decode(new(any)); err != io.EOF {
		writeAccessDecodeError(w, err)
		return
	}

	access, err := h.service.Grant(
		r.Context(),
		service.GrantAccessInput{
			ActorID:      actorID,
			DiaryID:      diaryID,
			TargetUserID: request.UserID,
			Permission: domain.AccessPermission(
				request.Permission,
			),
		},
	)

	if err != nil {
		writeAccessError(w, err)
		return
	}

	response.Success(
		w,
		http.StatusCreated,
		toAccessResponse(access),
	)
}

func toAccessResponse(
	access *domain.DiaryAccess,
) dto.DiaryAccessResponse {
	return dto.DiaryAccessResponse{
		DiaryID:    access.DiaryID,
		UserID:     access.UserID,
		Permission: string(access.Permission),
		GrantedBy:  access.GrantedBy,
		CreatedAt:  access.CreatedAt,
		UpdatedAt:  access.UpdatedAt,
	}
}

func writeAccessDecodeError(
	w http.ResponseWriter,
	err error,
) {
	var maxBytesErr *http.MaxBytesError

	if errors.As(err, &maxBytesErr) {
		response.Error(
			w,
			http.StatusRequestEntityTooLarge,
			"REQUEST_TOO_LARGE",
			"Request body exceeds the allowed size",
			nil,
		)

		return
	}

	response.Error(
		w,
		http.StatusBadRequest,
		"INVALID_JSON",
		"Request body must contain one valid JSON object",
		nil,
	)
}

func writeAccessError(
	w http.ResponseWriter,
	err error,
) {
	switch {
	case errors.Is(err, domain.ErrInvalidOwner):
		w.Header().Set(
			"WWW-Authenticate",
			"Bearer",
		)

		response.Error(
			w,
			http.StatusUnauthorized,
			"UNAUTHORIZED",
			"Authentication is required",
			nil,
		)

	case errors.Is(err, domain.ErrInvalidDiaryID):
		response.Error(
			w,
			http.StatusBadRequest,
			"INVALID_DIARY_ID",
			"A valid diary ID is required",
			nil,
		)

	case errors.Is(err, domain.ErrInvalidAccessGrant):
		response.Error(
			w,
			http.StatusBadRequest,
			"VALIDATION_ERROR",
			"A valid userId and permission are required",
			nil,
		)

	case errors.Is(err, domain.ErrSelfAccessGrant):
		response.Error(
			w,
			http.StatusBadRequest,
			"SELF_ACCESS_GRANT",
			"You cannot grant access to yourself",
			nil,
		)

	case errors.Is(
		err,
		domain.ErrAccessManagementForbidden,
	):
		response.Error(
			w,
			http.StatusForbidden,
			"ACCESS_MANAGEMENT_FORBIDDEN",
			"Only the diary owner can manage access",
			nil,
		)

	case errors.Is(err, domain.ErrDiaryNotFound):
		response.Error(
			w,
			http.StatusNotFound,
			"DIARY_NOT_FOUND",
			"Diary not found",
			nil,
		)

	case errors.Is(err, domain.ErrTargetUserNotFound):
		response.Error(
			w,
			http.StatusNotFound,
			"TARGET_USER_NOT_FOUND",
			"Target user not found",
			nil,
		)

	case errors.Is(err, domain.ErrDiaryIsPrivate):
		response.Error(
			w,
			http.StatusConflict,
			"DIARY_IS_PRIVATE",
			"A private diary cannot receive new access grants",
			nil,
		)

	case errors.Is(err, domain.ErrDiaryAccessExists):
		response.Error(
			w,
			http.StatusConflict,
			"DIARY_ACCESS_EXISTS",
			"The user already has access to this diary",
			nil,
		)

	default:
		slog.Error(
			"diary access operation failed",
			"error",
			err,
		)

		response.Error(
			w,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"An internal error occurred",
			nil,
		)
	}
}
