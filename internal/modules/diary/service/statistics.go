package service

import (
	"context"
	"time"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/dto"
)

type StatisticsRepository interface {
	GetDashboard(
		ctx context.Context,
		userID int64,
		now time.Time,
	) (*dto.DashboardStatistics, error)

	GetDiary(
		ctx context.Context,
		userID int64,
		diaryID int64,
		now time.Time,
	) (*dto.DiaryStatistics, error)
}

type StatisticsService struct {
	repository StatisticsRepository
	now        func() time.Time
}

func NewStatisticsService(
	repository StatisticsRepository,
) *StatisticsService {

	return &StatisticsService{
		repository: repository,
		now:        time.Now,
	}
}

func (s *StatisticsService) GetDashboard(
	ctx context.Context,
	userID int64,
) (*dto.DashboardStatistics, error) {

	if userID <= 0 {
		return nil, domain.ErrInvalidOwner
	}

	return s.repository.GetDashboard(
		ctx,
		userID,
		s.now().UTC(),
	)
}

func (s *StatisticsService) GetDiary(
	ctx context.Context,
	userID int64,
	diaryID int64,
) (*dto.DiaryStatistics, error) {

	if userID <= 0 {
		return nil, domain.ErrInvalidOwner
	}

	if diaryID <= 0 {
		return nil, domain.ErrInvalidDiaryID
	}

	return s.repository.GetDiary(
		ctx,
		userID,
		diaryID,
		s.now().UTC(),
	)
}
