package handler

import (
	"context"
	"errors"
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

type DiaryReadService interface {
	GetByID(
		ctx context.Context,
		userID int64,
		diaryID int64,
	) (*domain.Diary, error)

	List(
		ctx context.Context,
		userID int64,
		limit int32,
		offset int32,
	) (*domain.DiaryPage, error)
}

type DiaryReadHandler struct {
	service DiaryReadService
}

func NewDiaryReadHandler(
	service DiaryReadService,
) *DiaryReadHandler {
	return &DiaryReadHandler{
		service: service,
	}
}

func (h *DiaryReadHandler) GetByID(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	userID, ok := security.UserIDFromContext(
		r.Context(),
	)

	if !ok {
		writeDiaryReadError(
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
		writeDiaryReadError(
			w,
			domain.ErrInvalidDiaryID,
		)
		return
	}

	diary, err := h.service.GetByID(
		r.Context(),
		userID,
		diaryID,
	)

	if err != nil {
		writeDiaryReadError(w, err)
		return
	}

	response.Success(
		w,
		http.StatusOK,
		toDiaryResponse(diary),
	)
}

func (h *DiaryReadHandler) List(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	userID, ok := security.UserIDFromContext(
		r.Context(),
	)

	if !ok {
		writeDiaryReadError(
			w,
			domain.ErrInvalidOwner,
		)
		return
	}

	limit, offset, err := parseDiaryPagination(r)

	if err != nil {
		writeDiaryReadError(w, err)
		return
	}

	page, err := h.service.List(
		r.Context(),
		userID,
		limit,
		offset,
	)

	if err != nil {
		writeDiaryReadError(w, err)
		return
	}

	items := make(
		[]dto.DiaryResponse,
		0,
		len(page.Items),
	)

	for _, diary := range page.Items {
		items = append(
			items,
			toDiaryResponse(diary),
		)
	}

	response.Success(
		w,
		http.StatusOK,
		dto.DiaryListResponse{
			Items: items,
			Pagination: dto.PaginationResponse{
				Limit:   page.Limit,
				Offset:  page.Offset,
				HasMore: page.HasMore,
			},
		},
	)
}

func parseDiaryPagination(
	r *http.Request,
) (int32, int32, error) {
	query := r.URL.Query()

	limit := service.DefaultDiaryPageLimit
	var offset int32

	if values, exists := query["limit"]; exists {
		if len(values) != 1 {
			return 0, 0, domain.ErrInvalidPagination
		}

		value, err := strconv.ParseInt(
			values[0],
			10,
			32,
		)

		if err != nil ||
			value <= 0 ||
			value > int64(service.MaxDiaryPageLimit) {
			return 0, 0, domain.ErrInvalidPagination
		}

		limit = int32(value)
	}

	if values, exists := query["offset"]; exists {
		if len(values) != 1 {
			return 0, 0, domain.ErrInvalidPagination
		}

		value, err := strconv.ParseInt(
			values[0],
			10,
			32,
		)

		if err != nil || value < 0 {
			return 0, 0, domain.ErrInvalidPagination
		}

		offset = int32(value)
	}

	return limit, offset, nil
}

func writeDiaryReadError(
	w http.ResponseWriter,
	err error,
) {
	switch {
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

	case errors.Is(err, domain.ErrInvalidDiaryID):
		response.Error(
			w,
			http.StatusBadRequest,
			"INVALID_DIARY_ID",
			"Invalid diary ID",
			nil,
		)

	case errors.Is(err, domain.ErrInvalidPagination):
		response.Error(
			w,
			http.StatusBadRequest,
			"INVALID_PAGINATION",
			"Limit must be between 1 and 100 and offset must be a non-negative 32-bit integer",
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

	default:
		slog.Error(
			"diary operation failed",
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
