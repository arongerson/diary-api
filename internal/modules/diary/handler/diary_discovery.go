package handler

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"diary-api/internal/modules/diary/authorization"
	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/dto"
	"diary-api/internal/modules/diary/service"
	"diary-api/internal/platform/response"
	"diary-api/internal/platform/security"
)

type DiaryDiscoveryService interface {
	List(
		ctx context.Context,
		userID int64,
		criteria domain.DiaryDiscoveryCriteria,
	) (*domain.DiaryPage, error)
}

type DiaryDiscoveryHandler struct {
	service DiaryDiscoveryService
}

func NewDiaryDiscoveryHandler(
	service DiaryDiscoveryService,
) *DiaryDiscoveryHandler {

	return &DiaryDiscoveryHandler{
		service: service,
	}
}

func (h *DiaryDiscoveryHandler) List(
	w http.ResponseWriter,
	r *http.Request,
) {

	w.Header().Set("Cache-Control", "no-store")

	// 1. Retrieve the authenticated user.

	userID, ok := security.UserIDFromContext(
		r.Context(),
	)

	if !ok || userID <= 0 {
		writeDiaryReadError(
			w,
			domain.ErrInvalidOwner,
		)
		return
	}

	// 2. Parse and validate query parameters.

	criteria, err := parseDiaryDiscoveryCriteria(r)

	if err != nil {
		writeDiaryDiscoveryError(w, err)
		return
	}

	// 3. Retrieve matching diaries.

	page, err := h.service.List(
		r.Context(),
		userID,
		criteria,
	)

	if err != nil {
		writeDiaryDiscoveryError(w, err)
		return
	}

	// 4. Map domain objects into response DTOs.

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

	// 5. Return the existing response structure.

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

func parseDiaryDiscoveryCriteria(
	r *http.Request,
) (domain.DiaryDiscoveryCriteria, error) {

	criteria := domain.DiaryDiscoveryCriteria{
		Scope:  domain.DiaryScopeAll,
		Limit:  service.DefaultDiaryPageLimit,
		Offset: 0,
	}

	// ParseQuery returns an error for malformed
	// query strings instead of silently ignoring them.

	query, err := url.ParseQuery(r.URL.RawQuery)

	if err != nil {
		return criteria, errInvalidDiscoveryQuery
	}

	// 1. Parse scope.

	if values, exists := query["scope"]; exists {

		if len(values) != 1 || values[0] == "" {
			return criteria, domain.ErrInvalidDiaryScope
		}

		criteria.Scope = domain.DiaryScope(
			values[0],
		)
	}

	// 2. Parse permission.

	if values, exists := query["permission"]; exists {

		if len(values) != 1 || values[0] == "" {
			return criteria,
				domain.ErrInvalidDiaryPermission
		}

		criteria.Permission = authorization.Permission(
			values[0],
		)
	}

	// 3. Parse limit.

	if values, exists := query["limit"]; exists {

		if len(values) != 1 {
			return criteria, domain.ErrInvalidPagination
		}

		limit, err := strconv.ParseInt(
			values[0],
			10,
			32,
		)

		if err != nil {
			return criteria, domain.ErrInvalidPagination
		}

		criteria.Limit = int32(limit)
	}

	// 4. Parse offset.

	if values, exists := query["offset"]; exists {

		if len(values) != 1 {
			return criteria, domain.ErrInvalidPagination
		}

		offset, err := strconv.ParseInt(
			values[0],
			10,
			32,
		)

		if err != nil {
			return criteria, domain.ErrInvalidPagination
		}

		criteria.Offset = int32(offset)
	}

	// 5. Apply domain validation.

	if err := criteria.Validate(); err != nil {
		return criteria, err
	}

	return criteria, nil
}

var errInvalidDiscoveryQuery = errors.New(
	"malformed discovery query",
)

func writeDiaryDiscoveryError(
	w http.ResponseWriter,
	err error,
) {

	switch {

	case errors.Is(err, domain.ErrInvalidDiaryScope):

		response.Error(
			w,
			http.StatusBadRequest,
			"INVALID_DIARY_SCOPE",
			"Scope must be all, owned, or shared.",
			nil,
		)

	case errors.Is(err, domain.ErrInvalidDiaryPermission):

		response.Error(
			w,
			http.StatusBadRequest,
			"INVALID_DIARY_PERMISSION",
			"Permission must be OWNER, READ, or READ_WRITE.",
			nil,
		)

	case errors.Is(err, errInvalidDiscoveryQuery):

		response.Error(
			w,
			http.StatusBadRequest,
			"INVALID_QUERY",
			"The query string is malformed.",
			nil,
		)

	default:

		writeDiaryReadError(w, err)
	}
}
