package service

import (
	"context"
	"fmt"

	"diary-api/internal/modules/diary/domain"
)

const (
	DefaultDiaryPageLimit int32 = 20
	MaxDiaryPageLimit     int32 = 100
)

type DiaryReader interface {
	FindAccessibleByID(
		ctx context.Context,
		userID int64,
		diaryID int64,
	) (*domain.Diary, error)

	ListAccessible(
		ctx context.Context,
		userID int64,
		limit int32,
		offset int32,
	) ([]*domain.Diary, error)
}

type DiaryReadService struct {
	diaries DiaryReader
}

func NewDiaryReadService(
	diaries DiaryReader,
) *DiaryReadService {
	return &DiaryReadService{
		diaries: diaries,
	}
}

func (s *DiaryReadService) GetByID(
	ctx context.Context,
	userID int64,
	diaryID int64,
) (*domain.Diary, error) {
	if userID <= 0 {
		return nil, domain.ErrInvalidOwner
	}

	if diaryID <= 0 {
		return nil, domain.ErrInvalidDiaryID
	}

	diary, err := s.diaries.FindAccessibleByID(
		ctx,
		userID,
		diaryID,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"get diary: %w", err,
		)
	}

	return diary, nil
}

func (s *DiaryReadService) List(
	ctx context.Context,
	userID int64,
	limit int32,
	offset int32,
) (*domain.DiaryPage, error) {
	if userID <= 0 {
		return nil, domain.ErrInvalidOwner
	}

	if limit <= 0 ||
		limit > MaxDiaryPageLimit ||
		offset < 0 {
		return nil, domain.ErrInvalidPagination
	}

	diaries, err := s.diaries.ListAccessible(
		ctx,
		userID,
		limit+1,
		offset,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"list diaries: %w", err,
		)
	}

	hasMore := len(diaries) > int(limit)

	if hasMore {
		diaries = diaries[:int(limit)]
	}

	if diaries == nil {
		diaries = make([]*domain.Diary, 0)
	}

	return &domain.DiaryPage{
		Items:   diaries,
		Limit:   limit,
		Offset:  offset,
		HasMore: hasMore,
	}, nil
}
