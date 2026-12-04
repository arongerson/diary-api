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

func TestEntrySearchRepositoryValidation(t *testing.T) {
	repo := NewEntrySearchRepository(nil)

	tests := []struct {
		name    string
		userID  int64
		modify  func(*domain.EntrySearchCriteria)
		wantErr error
	}{
		{
			name:    "zero_user_id",
			userID:  0,
			wantErr: domain.ErrInvalidOwner,
		},
		{
			name:    "negative_user_id",
			userID:  -1,
			wantErr: domain.ErrInvalidOwner,
		},
		{
			name:   "empty_query",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.Query = ""
			},
			wantErr: domain.ErrInvalidSearchQuery,
		},
		{
			name:   "whitespace_query",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.Query = "   "
			},
			wantErr: domain.ErrInvalidSearchQuery,
		},
		{
			name:   "newest_sort_not_supported",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.Sort = domain.SearchSortNewest
			},
			wantErr: domain.ErrInvalidSearchSort,
		},
		{
			name:   "oldest_sort_not_supported",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.Sort = domain.SearchSortOldest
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
			name:   "limit_exceeds_internal_maximum",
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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			criteria := domain.EntrySearchCriteria{
				Query: "Florida",
				Sort:  domain.SearchSortRelevance,
				Limit: domain.DefaultSearchLimit,
			}

			if tt.modify != nil {
				tt.modify(&criteria)
			}

			results, err := repo.SearchText(
				context.Background(),
				tt.userID,
				criteria,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Errorf(
					"expected %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if results != nil {
				t.Error("expected nil results")
			}
		})
	}
}

func TestEntrySearchRepositoryUnsupportedFilters(
	t *testing.T,
) {
	repo := NewEntrySearchRepository(nil)

	tests := []struct {
		name   string
		modify func(*domain.EntrySearchCriteria)
	}{
		{
			name: "diary_id",
			modify: func(c *domain.EntrySearchCriteria) {
				id := int64(10)
				c.DiaryID = &id
			},
		},
		{
			name: "from_date",
			modify: func(c *domain.EntrySearchCriteria) {
				value := time.Now().UTC()
				c.FromDate = &value
			},
		},
		{
			name: "to_date",
			modify: func(c *domain.EntrySearchCriteria) {
				value := time.Now().UTC()
				c.ToDate = &value
			},
		},
		{
			name: "metadata_key",
			modify: func(c *domain.EntrySearchCriteria) {
				key := "weather"
				c.MetadataKey = &key
			},
		},
		{
			name: "metadata_value",
			modify: func(c *domain.EntrySearchCriteria) {
				key := "weather"
				value := "sunny"

				c.MetadataKey = &key
				c.MetadataValue = &value
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			criteria := domain.EntrySearchCriteria{
				Query: "Florida",
				Sort:  domain.SearchSortRelevance,
				Limit: domain.DefaultSearchLimit,
			}

			tt.modify(&criteria)

			results, err := repo.SearchText(
				context.Background(),
				42,
				criteria,
			)

			if err == nil {
				t.Fatal(
					"expected unsupported filter error",
				)
			}

			if results != nil {
				t.Error("expected nil results")
			}
		})
	}
}
