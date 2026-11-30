package handler

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/dto"
	"diary-api/internal/modules/diary/service"
	"diary-api/internal/platform/response"

	"github.com/go-chi/chi/v5"
)

type EntryReadService interface {
	GetByID(
		ctx context.Context,
		userID int64,
		diaryID int64,
		entryID int64,
	) (*domain.DiaryEntry, error)

	List(
		ctx context.Context,
		userID int64,
		diaryID int64,
		filter domain.EntryFilter,
	) (*domain.EntryPage, error)
}

type EntryReadHandler struct {
	service EntryReadService
}

func NewEntryReadHandler(
	service EntryReadService,
) *EntryReadHandler {
	return &EntryReadHandler{
		service: service,
	}
}

func (h *EntryReadHandler) GetByID(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	userID, diaryID, ok := mutationRequestIDs(w, r)

	if !ok {
		return
	}

	entryID, err := strconv.ParseInt(
		chi.URLParam(r, "entryId"),
		10,
		64,
	)

	if err != nil || entryID <= 0 {
		writeEntryError(
			w,
			domain.ErrInvalidEntryID,
		)
		return
	}

	entry, err := h.service.GetByID(
		r.Context(),
		userID,
		diaryID,
		entryID,
	)

	if err != nil {
		writeEntryError(w, err)
		return
	}

	response.Success(
		w,
		http.StatusOK,
		toEntryResponse(entry),
	)
}

func (h *EntryReadHandler) List(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	userID, diaryID, ok := mutationRequestIDs(w, r)

	if !ok {
		return
	}

	filter, err := parseEntryFilter(r)

	if err != nil {
		writeEntryError(w, err)
		return
	}

	result, err := h.service.List(
		r.Context(),
		userID,
		diaryID,
		filter,
	)

	if err != nil {
		writeEntryError(w, err)
		return
	}

	items := make(
		[]dto.EntryResponse,
		0,
		len(result.Items),
	)

	for _, entry := range result.Items {
		items = append(
			items,
			toEntryResponse(entry),
		)
	}

	response.Success(
		w,
		http.StatusOK,
		dto.EntryPageResponse{
			Items:      items,
			Page:       result.Page,
			Size:       result.Size,
			TotalItems: result.TotalItems,
			TotalPages: result.TotalPages,
			HasNext:    result.HasNext,
		},
	)
}

func parseEntryFilter(
	r *http.Request,
) (domain.EntryFilter, error) {
	filter := domain.EntryFilter{
		Page: 1,
		Size: service.DefaultEntryPageSize,
	}

	query := r.URL.Query()

	if query.Has("page") {
		values := query["page"]

		if len(values) != 1 {
			return filter,
				domain.ErrInvalidEntryPagination
		}

		value, err := strconv.ParseInt(
			values[0],
			10,
			32,
		)

		if err != nil ||
			value < 1 ||
			value > int64(service.MaxEntryPage) {
			return filter,
				domain.ErrInvalidEntryPagination
		}

		filter.Page = int32(value)
	}

	if query.Has("size") {
		values := query["size"]

		if len(values) != 1 {
			return filter,
				domain.ErrInvalidEntryPagination
		}

		value, err := strconv.ParseInt(
			values[0],
			10,
			32,
		)

		if err != nil ||
			value < 1 ||
			value > int64(service.MaxEntryPageSize) {
			return filter,
				domain.ErrInvalidEntryPagination
		}

		filter.Size = int32(value)
	}

	if query.Has("from") {
		values := query["from"]

		if len(values) != 1 {
			return filter,
				domain.ErrInvalidEntryDateRange
		}

		value, err := time.Parse(
			time.RFC3339Nano,
			values[0],
		)

		if err != nil {
			return filter,
				domain.ErrInvalidEntryDateRange
		}

		utc := value.UTC()
		filter.From = &utc
	}

	if query.Has("to") {
		values := query["to"]

		if len(values) != 1 {
			return filter,
				domain.ErrInvalidEntryDateRange
		}

		value, err := time.Parse(
			time.RFC3339Nano,
			values[0],
		)

		if err != nil {
			return filter,
				domain.ErrInvalidEntryDateRange
		}

		utc := value.UTC()
		filter.To = &utc
	}

	return filter, nil
}
