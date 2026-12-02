package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/platform/response"
	"diary-api/internal/platform/security"

	"github.com/go-chi/chi/v5"
)

type AccessRevokeHandlerService interface {
	Revoke(
		ctx context.Context,
		actorID int64,
		diaryID int64,
		targetUserID int64,
	) error
}

type AccessRevokeHandler struct {
	service AccessRevokeHandlerService
}

func NewAccessRevokeHandler(
	service AccessRevokeHandlerService,
) *AccessRevokeHandler {

	return &AccessRevokeHandler{
		service: service,
	}
}

func (h *AccessRevokeHandler) Revoke(
	w http.ResponseWriter,
	r *http.Request,
) {

	w.Header().Set("Cache-Control", "no-store")

	// 1. Retrieve the authenticated actor.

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

	// 2. Parse the diary ID.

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

	// 3. Parse the target user ID.

	targetUserID, err := strconv.ParseInt(
		chi.URLParam(r, "userId"),
		10,
		64,
	)

	if err != nil || targetUserID <= 0 {
		writeAccessRevokeError(
			w,
			domain.ErrInvalidAccessTarget,
		)

		return
	}

	// 4. Revoke access.

	err = h.service.Revoke(
		r.Context(),
		actorID,
		diaryID,
		targetUserID,
	)

	if err != nil {
		writeAccessRevokeError(w, err)
		return
	}

	// 5. Return an empty successful response.

	w.WriteHeader(http.StatusNoContent)
}

func writeAccessRevokeError(
	w http.ResponseWriter,
	err error,
) {

	if errors.Is(
		err,
		domain.ErrCannotRevokeOwnerAccess,
	) {

		response.Error(
			w,
			http.StatusBadRequest,
			"CANNOT_REVOKE_OWNER_ACCESS",
			"The diary owner's access cannot be revoked",
			nil,
		)

		return
	}

	writeAccessUpdateError(w, err)
}
