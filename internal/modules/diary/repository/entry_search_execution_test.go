package repository

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/search"
)

func TestEntrySearchRepositorySearchValidation(
	t *testing.T,
) {
	repo := NewEntrySearchRepository(nil)

	diaryID := int64(12)
	invalidDiaryID := int64(-1)

	from := time.Date(
		2026, time.July, 1,
		12, 0, 0, 0,
		time.UTC,
	)

	invalidTo := from.Add(-time.Hour)

	metadataValue := "sunny"

	tests := []struct {
		name    string
		userID  int64
		modify  func(*domain.EntrySearchCriteria)
		wantErr error
	}{
		{
			name:    "zero_actor_id",
			userID:  0,
			wantErr: domain.ErrInvalidOwner,
		},
		{
			name:    "negative_actor_id",
			userID:  -1,
			wantErr: domain.ErrInvalidOwner,
		},
		{
			name:   "no_search_criteria",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.Query = ""
			},
			wantErr: domain.ErrInvalidSearchCriteria,
		},
		{
			name:   "whitespace_only_query",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.Query = "   "
			},
			wantErr: domain.ErrInvalidSearchCriteria,
		},
		{
			name:   "invalid_short_query",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.Query = "ab"
			},
			wantErr: domain.ErrInvalidSearchQuery,
		},
		{
			name:   "invalid_long_query",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.Query = strings.Repeat(
					"a",
					domain.MaxSearchQueryLength+1,
				)
			},
			wantErr: domain.ErrInvalidSearchQuery,
		},
		{
			name:   "too_many_search_terms",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.Query = strings.TrimSpace(
					strings.Repeat(
						"word ",
						search.MaxSearchTerms+1,
					),
				)
			},
			wantErr: search.ErrTooManySearchTerms,
		},
		{
			name:   "invalid_diary_id",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.DiaryID = &invalidDiaryID
			},
			wantErr: domain.ErrInvalidDiaryID,
		},
		{
			name:   "reversed_date_range",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.FromDate = &from
				c.ToDate = &invalidTo
			},
			wantErr: domain.ErrInvalidSearchDateRange,
		},
		{
			name:   "equal_date_boundaries",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.FromDate = &from
				c.ToDate = &from
			},
			wantErr: domain.ErrInvalidSearchDateRange,
		},
		{
			name:   "invalid_sort",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.Sort = domain.SearchSort("invalid")
			},
			wantErr: domain.ErrInvalidSearchSort,
		},
		{
			name:   "relevance_without_text",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.Query = ""
				c.DiaryID = &diaryID
				c.Sort = domain.SearchSortRelevance
			},
			wantErr: domain.ErrInvalidSearchSort,
		},
		{
			name:   "zero_limit",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.Limit = 0
			},
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:   "negative_limit",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.Limit = -1
			},
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:   "limit_above_internal_maximum",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.Limit = domain.MaxSearchLimit + 2
			},
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:   "negative_offset",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.Offset = -1
			},
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:   "metadata_value_without_key",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.MetadataValue = &metadataValue
			},
			wantErr: domain.ErrInvalidMetadataFilter,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			criteria := domain.EntrySearchCriteria{
				Query: "Florida",
				Limit: domain.DefaultSearchLimit,
			}

			if tt.modify != nil {
				tt.modify(&criteria)
			}

			results, err := repo.Search(
				context.Background(),
				tt.userID,
				criteria,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Errorf(
					"expected error %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if results != nil {
				t.Errorf(
					"expected nil results, got %v",
					results,
				)
			}
		})
	}
}

// Compile-time verification of the general-purpose
// search repository method contract.
var _ interface {
	Search(
		context.Context,
		int64,
		domain.EntrySearchCriteria,
	) ([]*domain.EntrySearchResult, error)
} = (*EntrySearchRepository)(nil)
