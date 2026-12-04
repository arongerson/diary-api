package service

import (
	"context"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/search"
)

type EntrySearcher interface {
	Search(
		ctx context.Context,
		userID int64,
		criteria domain.EntrySearchCriteria,
	) ([]*domain.EntrySearchResult, error)
}

type EntrySearchService struct {
	repository EntrySearcher
}

func NewEntrySearchService(
	repository EntrySearcher,
) *EntrySearchService {
	return &EntrySearchService{
		repository: repository,
	}
}

func (s *EntrySearchService) Search(
	ctx context.Context,
	userID int64,
	criteria domain.EntrySearchCriteria,
) (*domain.EntrySearchPage, error) {

	if userID <= 0 {
		return nil, domain.ErrInvalidOwner
	}

	criteria = criteria.Normalize()

	if err := criteria.Validate(); err != nil {
		return nil, err
	}

	if _, err := search.Prepare(criteria.Query); err != nil {
		return nil, domain.ErrInvalidSearchQuery
	}

	requestedLimit := criteria.Limit

	// Request one additional result to determine
	// whether another page exists.
	criteria.Limit++

	items, err := s.repository.Search(
		ctx,
		userID,
		criteria,
	)

	if err != nil {
		return nil, err
	}

	hasMore := len(items) > int(requestedLimit)

	if hasMore {
		items = items[:int(requestedLimit)]
	}

	if items == nil {
		items = make([]*domain.EntrySearchResult, 0)
	}

	return &domain.EntrySearchPage{
		Items:   items,
		Limit:   requestedLimit,
		Offset:  criteria.Offset,
		HasMore: hasMore,
	}, nil
}
