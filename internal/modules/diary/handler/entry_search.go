package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/dto"
	"diary-api/internal/platform/response"
	"diary-api/internal/platform/security"
)

type EntrySearchUseCase interface {
	Search(
		ctx context.Context,
		userID int64,
		criteria domain.EntrySearchCriteria,
	) (*domain.EntrySearchPage, error)
}

type EntrySearchHandler struct {
	service EntrySearchUseCase
}

func NewEntrySearchHandler(
	service EntrySearchUseCase,
) *EntrySearchHandler {
	return &EntrySearchHandler{
		service: service,
	}
}

var errInvalidEntrySearchQuery = errors.New(
	"invalid search query parameters",
)

func (h *EntrySearchHandler) Search(
	w http.ResponseWriter,
	r *http.Request,
) {

	w.Header().Set("Cache-Control", "no-store")

	userID, ok := security.UserIDFromContext(r.Context())

	if !ok || userID <= 0 {
		response.Error(
			w,
			http.StatusUnauthorized,
			"UNAUTHORIZED",
			"Authentication required",
			nil,
		)
		return
	}

	criteria, err := parseEntrySearchCriteria(
		r.URL.RawQuery,
	)

	if err != nil {
		writeEntrySearchError(w, err)
		return
	}

	page, err := h.service.Search(
		r.Context(),
		userID,
		criteria,
	)

	if err != nil {
		writeEntrySearchError(w, err)
		return
	}

	response.Success(
		w,
		http.StatusOK,
		toEntrySearchResponse(page),
	)
}

func parseEntrySearchCriteria(
	rawQuery string,
) (domain.EntrySearchCriteria, error) {

	criteria := domain.EntrySearchCriteria{
		Limit:  domain.DefaultSearchLimit,
		Offset: 0,
	}

	values, err := url.ParseQuery(rawQuery)

	if err != nil {
		return criteria, errInvalidEntrySearchQuery
	}

	knownParameters := []string{
		"q",
		"diaryId",
		"fromDate",
		"toDate",
		"metadataKey",
		"metadataValue",
		"sort",
		"limit",
		"offset",
	}

	// Reject duplicate recognized parameters.
	for _, name := range knownParameters {
		if len(values[name]) > 1 {
			return criteria, errInvalidEntrySearchQuery
		}
	}

	if values.Has("q") {
		criteria.Query = strings.TrimSpace(
			values.Get("q"),
		)

		if criteria.Query == "" {
			return criteria, domain.ErrInvalidSearchQuery
		}
	}

	if values.Has("diaryId") {
		value, err := strconv.ParseInt(
			values.Get("diaryId"),
			10,
			64,
		)

		if err != nil || value <= 0 {
			return criteria, domain.ErrInvalidDiaryID
		}

		criteria.DiaryID = &value
	}

	if values.Has("fromDate") {
		value, err := time.Parse(
			time.RFC3339,
			values.Get("fromDate"),
		)

		if err != nil {
			return criteria, domain.ErrInvalidSearchDateRange
		}

		value = value.UTC()
		criteria.FromDate = &value
	}

	if values.Has("toDate") {
		value, err := time.Parse(
			time.RFC3339,
			values.Get("toDate"),
		)

		if err != nil {
			return criteria, domain.ErrInvalidSearchDateRange
		}

		value = value.UTC()
		criteria.ToDate = &value
	}

	if values.Has("metadataKey") {
		value := values.Get("metadataKey")

		if value == "" {
			return criteria, domain.ErrInvalidMetadataFilter
		}

		criteria.MetadataKey = &value
	}

	if values.Has("metadataValue") {
		value := values.Get("metadataValue")
		criteria.MetadataValue = &value
	}

	if values.Has("sort") {
		value := values.Get("sort")

		if value == "" {
			return criteria, domain.ErrInvalidSearchSort
		}

		criteria.Sort = domain.SearchSort(value)
	}

	if values.Has("limit") {
		value, err := strconv.ParseInt(
			values.Get("limit"),
			10,
			32,
		)

		if err != nil {
			return criteria, domain.ErrInvalidPagination
		}

		criteria.Limit = int32(value)
	}

	if values.Has("offset") {
		value, err := strconv.ParseInt(
			values.Get("offset"),
			10,
			32,
		)

		if err != nil {
			return criteria, domain.ErrInvalidPagination
		}

		criteria.Offset = int32(value)
	}

	return criteria, nil
}

func toEntrySearchResponse(
	page *domain.EntrySearchPage,
) dto.EntrySearchResponse {

	items := make(
		[]dto.EntrySearchResultResponse,
		0,
		len(page.Items),
	)

	for _, item := range page.Items {

		items = append(
			items,
			dto.EntrySearchResultResponse{
				ID:                  item.ID,
				DiaryID:             item.DiaryID,
				DiaryName:           item.DiaryName,
				OwnerID:             item.OwnerID,
				Title:               item.Title,
				Description:         item.Description,
				OccurredAt:          item.OccurredAt,
				IsPrivate:           item.IsPrivate,
				Version:             item.Version,
				KeyValues:           item.KeyValues,
				EffectivePermission: string(item.EffectivePermission),
			},
		)
	}

	return dto.EntrySearchResponse{
		Items: items,
		Pagination: dto.PaginationResponse{
			Limit:   page.Limit,
			Offset:  page.Offset,
			HasMore: page.HasMore,
		},
	}
}

func writeEntrySearchError(
	w http.ResponseWriter,
	err error,
) {

	status := http.StatusBadRequest

	var code string
	var message string

	switch {

	case errors.Is(err, domain.ErrInvalidOwner):
		status = http.StatusUnauthorized
		code = "UNAUTHORIZED"
		message = "Authentication required"

	case errors.Is(err, domain.ErrInvalidSearchCriteria):
		code = "INVALID_SEARCH_CRITERIA"
		message = "At least one search criterion is required"

	case errors.Is(err, domain.ErrInvalidSearchQuery):
		code = "INVALID_SEARCH_QUERY"
		message = "Invalid search text"

	case errors.Is(err, domain.ErrInvalidDiaryID):
		code = "INVALID_DIARY_ID"
		message = "Invalid diary ID"

	case errors.Is(err, domain.ErrInvalidSearchDateRange):
		code = "INVALID_DATE_RANGE"
		message = "Invalid search date range"

	case errors.Is(err, domain.ErrInvalidMetadataFilter):
		code = "INVALID_METADATA_FILTER"
		message = "Invalid metadata filter"

	case errors.Is(err, domain.ErrInvalidSearchSort):
		code = "INVALID_SEARCH_SORT"
		message = "Invalid search sort"

	case errors.Is(err, domain.ErrInvalidPagination):
		code = "INVALID_PAGINATION"
		message = "Invalid pagination parameters"

	case errors.Is(err, errInvalidEntrySearchQuery):
		code = "INVALID_QUERY"
		message = "Invalid search query parameters"

	default:
		status = http.StatusInternalServerError
		code = "INTERNAL_ERROR"
		message = "Unable to search diary entries"

		slog.Error("entry search failed")
	}

	response.Error(
		w,
		status,
		code,
		message,
		nil,
	)
}
