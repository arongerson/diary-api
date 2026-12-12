package handler

import (
	"context"
	"net/http"
	"strconv"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/dto"
	"diary-api/internal/platform/response"
	"diary-api/internal/platform/security"

	"github.com/go-chi/chi/v5"
)

type StatisticsUseCase interface {
	GetDashboard(
		ctx context.Context,
		userID int64,
	) (*dto.DashboardStatistics, error)

	GetDiary(
		ctx context.Context,
		userID int64,
		diaryID int64,
	) (*dto.DiaryStatistics, error)
}

type StatisticsHandler struct {
	service StatisticsUseCase
}

func NewStatisticsHandler(
	service StatisticsUseCase,
) *StatisticsHandler {

	return &StatisticsHandler{
		service: service,
	}
}

func (h *StatisticsHandler) GetDashboard(
	w http.ResponseWriter,
	r *http.Request,
) {

	w.Header().Set(
		"Cache-Control",
		"no-store",
	)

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

	result, err := h.service.GetDashboard(
		r.Context(),
		userID,
	)

	if err != nil {

		writeDiaryReadError(w, err)

		return
	}

	response.Success(
		w,
		http.StatusOK,
		result,
	)
}

func (h *StatisticsHandler) GetDiary(
	w http.ResponseWriter,
	r *http.Request,
) {

	w.Header().Set(
		"Cache-Control",
		"no-store",
	)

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

	result, err := h.service.GetDiary(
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
		result,
	)
}
