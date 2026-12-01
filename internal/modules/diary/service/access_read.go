package service

import (
	"context"
	"fmt"

	"diary-api/internal/modules/diary/domain"
)

type AccessReader interface {
	List(
		ctx context.Context,
		actorID int64,
		diaryID int64,
		limit int32,
		offset int32,
	) ([]*domain.DiaryCollaborator, error)
}

type AccessReadService struct {
	access AccessReader
}

func NewAccessReadService(
	access AccessReader,
) *AccessReadService {
	return &AccessReadService{
		access: access,
	}
}

func (s *AccessReadService) List(
	ctx context.Context,
	actorID int64,
	diaryID int64,
	limit int32,
	offset int32,
) (*domain.DiaryAccessPage, error) {

	if actorID <= 0 {
		return nil, domain.ErrInvalidOwner
	}

	if diaryID <= 0 {
		return nil, domain.ErrInvalidDiaryID
	}

	if limit < 1 ||
		limit > MaxDiaryPageLimit ||
		offset < 0 {

		return nil, domain.ErrInvalidPagination
	}

	collaborators, err := s.access.List(
		ctx,
		actorID,
		diaryID,
		limit+1,
		offset,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"list diary collaborators: %w",
			err,
		)
	}

	hasMore := len(collaborators) > int(limit)

	if hasMore {
		collaborators = collaborators[:int(limit)]
	}

	if collaborators == nil {
		collaborators = make(
			[]*domain.DiaryCollaborator,
			0,
		)
	}

	return &domain.DiaryAccessPage{
		Items:   collaborators,
		Limit:   limit,
		Offset:  offset,
		HasMore: hasMore,
	}, nil
}
