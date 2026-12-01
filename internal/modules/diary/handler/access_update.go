package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/dto"
	"diary-api/internal/platform/response"
	"diary-api/internal/platform/security"

	"github.com/go-chi/chi/v5"
)

type AccessUpdateHandlerService interface {
	UpdatePermission(
		ctx context.Context,
		actorID int64,
		diaryID int64,
		targetUserID int64,
		permission domain.AccessPermission,
	) (*domain.DiaryAccess, error)
}

type AccessUpdateHandler struct {
	service AccessUpdateHandlerService
}

func NewAccessUpdateHandler(
	service AccessUpdateHandlerService,
) *AccessUpdateHandler {

	return &AccessUpdateHandler{
		service: service,
	}
}

func (h *AccessUpdateHandler) UpdatePermission(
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
		writeAccessUpdateError(
			w,
			domain.ErrInvalidAccessTarget,
		)

		return
	}

	// 4. Limit and decode the request body.

	r.Body = http.MaxBytesReader(
		w,
		r.Body,
		16*1024,
	)

	decoder := json.NewDecoder(r.Body)

	decoder.DisallowUnknownFields()

	var request *dto.UpdateAccessRequest

	if err := decoder.Decode(&request); err != nil {
		writeAccessUpdateDecodeError(w, err)
		return
	}

	if request == nil {
		writeAccessUpdateDecodeError(w, nil)
		return
	}

	if err := decoder.Decode(new(any)); err != io.EOF {
		writeAccessUpdateDecodeError(w, err)
		return
	}

	// 5. Validate the permission.

	permission := domain.AccessPermission(
		request.Permission,
	)

	if !permission.IsValid() {
		writeAccessUpdateError(
			w,
			domain.ErrInvalidPermissionUpdate,
		)

		return
	}

	// 6. Execute the update.

	access, err := h.service.UpdatePermission(
		r.Context(),
		actorID,
		diaryID,
		targetUserID,
		permission,
	)

	if err != nil {
		writeAccessUpdateError(w, err)
		return
	}

	// 7. Return the updated grant.

	response.Success(
		w,
		http.StatusOK,
		toAccessResponse(access),
	)
}

func writeAccessUpdateError(
	w http.ResponseWriter,
	err error,
) {

	switch {

	case errors.Is(
		err,
		domain.ErrInvalidAccessTarget,
	):
		response.Error(
			w,
			http.StatusBadRequest,
			"INVALID_USER_ID",
			"Invalid target user ID",
			nil,
		)

	case errors.Is(
		err,
		domain.ErrCannotModifyOwnerAccess,
	):
		response.Error(
			w,
			http.StatusBadRequest,
			"CANNOT_MODIFY_OWNER_ACCESS",
			"The diary owner's permissions cannot be modified",
			nil,
		)

	case errors.Is(
		err,
		domain.ErrInvalidPermissionUpdate,
	):
		response.Error(
			w,
			http.StatusBadRequest,
			"INVALID_PERMISSION",
			"Permission must be READ or READ_WRITE",
			nil,
		)

	case errors.Is(
		err,
		domain.ErrAccessGrantNotFound,
	):
		response.Error(
			w,
			http.StatusNotFound,
			"ACCESS_GRANT_NOT_FOUND",
			"Access grant not found",
			nil,
		)

	default:
		writeAccessError(w, err)
	}
}

func writeAccessUpdateDecodeError(
	w http.ResponseWriter,
	err error,
) {

	var maxBytesError *http.MaxBytesError

	if errors.As(err, &maxBytesError) {
		response.Error(
			w,
			http.StatusRequestEntityTooLarge,
			"REQUEST_TOO_LARGE",
			"Request body is too large",
			nil,
		)

		return
	}

	response.Error(
		w,
		http.StatusBadRequest,
		"INVALID_JSON",
		"Invalid JSON request body",
		nil,
	)
}
