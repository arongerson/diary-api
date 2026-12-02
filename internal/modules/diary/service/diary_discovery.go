package service

import (
	"context"
	"fmt"

	"diary-api/internal/modules/diary/domain"
)

type DiaryDiscoveryReader interface {
	ListAccessibleFiltered(
		ctx context.Context,
		userID int64,
		criteria domain.DiaryDiscoveryCriteria,
	) ([]*domain.Diary, error)
}

type DiaryDiscoveryService struct {
	diaries DiaryDiscoveryReader
}

func NewDiaryDiscoveryService(
	diaries DiaryDiscoveryReader,
) *DiaryDiscoveryService {

	return &DiaryDiscoveryService{
		diaries: diaries,
	}
}

func (s *DiaryDiscoveryService) List(
	ctx context.Context,
	userID int64,
	criteria domain.DiaryDiscoveryCriteria,
) (*domain.DiaryPage, error) {

	// 1. Validate the authenticated actor.

	if userID <= 0 {
		return nil, domain.ErrInvalidOwner
	}

	// 2. Validate the discovery criteria.

	if err := criteria.Validate(); err != nil {
		return nil, err
	}

	// 3. Request one additional record to determine
	// whether another page exists.

	queryCriteria := criteria
	queryCriteria.Limit++

	// 4. Retrieve matching diaries.

	diaries, err := s.diaries.ListAccessibleFiltered(
		ctx,
		userID,
		queryCriteria,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"discover accessible diaries: %w",
			err,
		)
	}

	// 5. Determine whether more results exist.

	hasMore := len(diaries) > int(criteria.Limit)

	if hasMore {
		diaries = diaries[:int(criteria.Limit)]
	}

	// 6. Ensure empty results serialize as an array.

	if diaries == nil {
		diaries = make([]*domain.Diary, 0)
	}

	// 7. Return the requested page.

	return &domain.DiaryPage{
		Items:   diaries,
		Limit:   criteria.Limit,
		Offset:  criteria.Offset,
		HasMore: hasMore,
	}, nil
}
