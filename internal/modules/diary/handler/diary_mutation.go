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

type DiaryMutationService interface {
	Update(
		ctx context.Context,
		userID int64,
		diaryID int64,
		update domain.DiaryUpdate,
	) (*domain.Diary, error)

	Delete(
		ctx context.Context,
		userID int64,
		diaryID int64,
	) error
}

type DiaryMutationHandler struct {
	service DiaryMutationService
}

func NewDiaryMutationHandler(
	service DiaryMutationService,
) *DiaryMutationHandler {
	return &DiaryMutationHandler{
		service: service,
	}
}

func (h *DiaryMutationHandler) Update(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	userID, diaryID, ok := mutationRequestIDs(w, r)

	if !ok {
		return
	}

	r.Body = http.MaxBytesReader(
		w,
		r.Body,
		16*1024,
	)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var request *dto.UpdateDiaryRequest

	if err := decoder.Decode(&request); err != nil {
		writeMutationDecodeError(w, err)
		return
	}

	if err := decoder.Decode(new(any)); err != io.EOF {
		writeMutationDecodeError(w, err)
		return
	}

	if request == nil {
		writeMutationDecodeError(w, nil)
		return
	}

	if request.Name.Null {
		writeDiaryMutationError(
			w,
			domain.ErrInvalidDiaryName,
		)
		return
	}

	if request.IsPrivate.Null {
		response.Error(
			w,
			http.StatusBadRequest,
			"VALIDATION_ERROR",
			"isPrivate cannot be null",
			map[string]string{
				"isPrivate": "not_null",
			},
		)
		return
	}

	update := domain.DiaryUpdate{
		DescriptionPresent: request.Description.Present,
	}

	if request.Name.Present {
		update.Name = &request.Name.Value
	}

	if request.Description.Present &&
		!request.Description.Null {
		update.Description = &request.Description.Value
	}

	if request.IsPrivate.Present {
		update.IsPrivate = &request.IsPrivate.Value
	}

	diary, err := h.service.Update(
		r.Context(),
		userID,
		diaryID,
		update,
	)

	if err != nil {
		writeDiaryMutationError(w, err)
		return
	}

	response.Success(
		w,
		http.StatusOK,
		toDiaryResponse(diary),
	)
}

func (h *DiaryMutationHandler) Delete(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	userID, diaryID, ok := mutationRequestIDs(w, r)

	if !ok {
		return
	}

	if err := h.service.Delete(
		r.Context(),
		userID,
		diaryID,
	); err != nil {
		writeDiaryMutationError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func mutationRequestIDs(
	w http.ResponseWriter,
	r *http.Request,
) (int64, int64, bool) {
	userID, ok := security.UserIDFromContext(
		r.Context(),
	)

	if !ok {
		writeDiaryReadError(
			w,
			domain.ErrInvalidOwner,
		)
		return 0, 0, false
	}

	diaryID, err := strconv.ParseInt(
		chi.URLParam(r, "id"),
		10,
		64,
	)

	if err != nil || diaryID <= 0 {
		writeDiaryReadError(
			w,
			domain.ErrInvalidDiaryID,
		)
		return 0, 0, false
	}

	return userID, diaryID, true
}

func writeMutationDecodeError(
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

func writeDiaryMutationError(
	w http.ResponseWriter,
	err error,
) {
	switch {
	case errors.Is(err, domain.ErrEmptyDiaryUpdate):
		response.Error(
			w,
			http.StatusBadRequest,
			"EMPTY_UPDATE",
			"At least one update field is required",
			nil,
		)

	case errors.Is(err, domain.ErrInvalidDiaryName):
		response.Error(
			w,
			http.StatusBadRequest,
			"VALIDATION_ERROR",
			"Name must contain between 1 and 100 characters",
			map[string]string{
				"name": "invalid",
			},
		)

	case errors.Is(
		err,
		domain.ErrInvalidDiaryDescription,
	):
		response.Error(
			w,
			http.StatusBadRequest,
			"VALIDATION_ERROR",
			"Description must not exceed 1000 characters",
			map[string]string{
				"description": "max",
			},
		)

	default:
		writeDiaryReadError(w, err)
	}
}
