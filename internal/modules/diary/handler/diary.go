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
)

type DiaryService interface {
	Create(
		ctx context.Context,
		input service.CreateDiaryInput,
	) (*domain.Diary, error)
}

type DiaryHandler struct {
	service DiaryService
}

func NewDiaryHandler(
	service DiaryService,
) *DiaryHandler {
	return &DiaryHandler{
		service: service,
	}
}

func (h *DiaryHandler) Create(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	ownerID, ok := security.UserIDFromContext(
		r.Context(),
	)

	if !ok {
		w.Header().Set(
			"WWW-Authenticate",
			`Bearer realm="diary-api"`,
		)

		response.Error(
			w,
			http.StatusUnauthorized,
			"UNAUTHORIZED",
			"Authentication required",
			nil,
		)

		return
	}

	r.Body = http.MaxBytesReader(
		w,
		r.Body,
		16*1024,
	)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var req dto.CreateDiaryRequest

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

	diary, err := h.service.Create(
		r.Context(),
		service.CreateDiaryInput{
			OwnerID:     ownerID,
			Name:        req.Name,
			Description: req.Description,
			IsPrivate:   req.IsPrivate,
		},
	)

	if err != nil {
		switch {
		case errors.Is(err, domain.ErrInvalidDiary):
			response.Error(
				w,
				http.StatusBadRequest,
				"INVALID_DIARY",
				"Name must contain 1 to 100 characters and description must not exceed 1000 characters",
				nil,
			)

		case errors.Is(err, domain.ErrInvalidOwner):
			w.Header().Set(
				"WWW-Authenticate",
				`Bearer realm="diary-api"`,
			)

			response.Error(
				w,
				http.StatusUnauthorized,
				"UNAUTHORIZED",
				"Authentication required",
				nil,
			)

		default:
			slog.Error(
				"diary creation failed",
				"ownerID", ownerID,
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

	w.Header().Set(
		"Location",
		"/api/v1/diaries/"+
			strconv.FormatInt(diary.ID, 10),
	)

	response.Success(
		w,
		http.StatusCreated,
		toDiaryResponse(diary),
	)
}

func toDiaryResponse(
	diary *domain.Diary,
) dto.DiaryResponse {

	return dto.DiaryResponse{
		ID:                  diary.ID,
		Name:                diary.Name,
		Description:         diary.Description,
		OwnerID:             diary.OwnerID,
		IsPrivate:           diary.IsPrivate,
		EffectivePermission: string(diary.EffectivePermission),
		CreatedAt:           diary.CreatedAt,
		UpdatedAt:           diary.UpdatedAt,
	}
}

func writeDecodeError(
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
