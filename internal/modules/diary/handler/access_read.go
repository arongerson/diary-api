package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/dto"
	"diary-api/internal/platform/response"
	"diary-api/internal/platform/security"

	"github.com/go-chi/chi/v5"
)

type AccessListService interface {
	List(
		ctx context.Context,
		actorID int64,
		diaryID int64,
		limit int32,
		offset int32,
	) (*domain.DiaryAccessPage, error)
}

type AccessReadHandler struct {
	service AccessListService
}

func NewAccessReadHandler(
	service AccessListService,
) *AccessReadHandler {
	return &AccessReadHandler{
		service: service,
	}
}

func (h *AccessReadHandler) List(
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

	limit, offset, err := parseDiaryPagination(r)

	if err != nil {
		writeDiaryReadError(
			w,
			domain.ErrInvalidPagination,
		)

		return
	}

	page, err := h.service.List(
		r.Context(),
		actorID,
		diaryID,
		limit,
		offset,
	)

	if err != nil {
		if errors.Is(
			err,
			domain.ErrInvalidPagination,
		) {
			writeDiaryReadError(w, err)
			return
		}

		writeAccessError(w, err)
		return
	}

	items := make(
		[]dto.DiaryCollaboratorResponse,
		0,
		len(page.Items),
	)

	for _, collaborator := range page.Items {
		items = append(
			items,
			dto.DiaryCollaboratorResponse{
				DiaryAccessResponse: toAccessResponse(
					&collaborator.DiaryAccess,
				),
				Username: collaborator.Username,
			},
		)
	}

	response.Success(
		w,
		http.StatusOK,
		dto.DiaryAccessListResponse{
			Items: items,
			Pagination: dto.PaginationResponse{
				Limit:   page.Limit,
				Offset:  page.Offset,
				HasMore: page.HasMore,
			},
		},
	)
}
