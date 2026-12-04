package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func searchTestPointer[T any](value T) *T {
	return &value
}

func TestEntrySearchCriteriaNormalize(t *testing.T) {

	t.Run("trim_query_and_default_relevance", func(t *testing.T) {

		criteria := EntrySearchCriteria{
			Query: "  Florida  ",
			Limit: 20,
		}.Normalize()

		if criteria.Query != "Florida" {
			t.Errorf("unexpected query: %q", criteria.Query)
		}

		if criteria.Sort != SearchSortRelevance {
			t.Errorf("unexpected sort: %s", criteria.Sort)
		}
	})

	t.Run("default_newest_without_query", func(t *testing.T) {

		criteria := EntrySearchCriteria{
			DiaryID: searchTestPointer(int64(15)),
			Limit:   20,
		}.Normalize()

		if criteria.Sort != SearchSortNewest {
			t.Errorf("unexpected sort: %s", criteria.Sort)
		}
	})

	t.Run("preserve_explicit_sort", func(t *testing.T) {

		criteria := EntrySearchCriteria{
			Query: "Florida",
			Sort:  SearchSortOldest,
			Limit: 20,
		}.Normalize()

		if criteria.Sort != SearchSortOldest {
			t.Errorf("unexpected sort: %s", criteria.Sort)
		}
	})

	t.Run("normalize_dates_to_utc", func(t *testing.T) {

		location := time.FixedZone("EST", -5*60*60)

		from := time.Date(
			2026, 1, 1, 0, 0, 0, 0, location,
		)

		to := from.Add(24 * time.Hour)

		criteria := EntrySearchCriteria{
			FromDate: &from,
			ToDate:   &to,
			Limit:    20,
		}.Normalize()

		if criteria.FromDate.Location() != time.UTC {
			t.Error("fromDate must be UTC")
		}

		if criteria.ToDate.Location() != time.UTC {
			t.Error("toDate must be UTC")
		}

		if !criteria.FromDate.Equal(from) {
			t.Error("normalization changed fromDate instant")
		}

		if !criteria.ToDate.Equal(to) {
			t.Error("normalization changed toDate instant")
		}

		if from.Location() != location {
			t.Error("normalization modified original timestamp")
		}
	})

	t.Run("preserve_metadata_exactly", func(t *testing.T) {

		criteria := EntrySearchCriteria{
			MetadataKey:   searchTestPointer("Mood"),
			MetadataValue: searchTestPointer(" Happy "),
			Limit:         20,
		}.Normalize()

		if *criteria.MetadataKey != "Mood" {
			t.Error("metadata key was modified")
		}

		if *criteria.MetadataValue != " Happy " {
			t.Error("metadata value was modified")
		}
	})
}

func TestEntrySearchCriteriaValidate(t *testing.T) {

	from := time.Date(
		2026, 1, 1, 0, 0, 0, 0, time.UTC,
	)

	to := from.Add(24 * time.Hour)

	tests := []struct {
		name    string
		change  func(*EntrySearchCriteria)
		wantErr error
	}{
		{
			name: "valid_text_search",
		},
		{
			name: "valid_diary_filter",
			change: func(c *EntrySearchCriteria) {
				c.Query = ""
				c.DiaryID = searchTestPointer(int64(15))
			},
		},
		{
			name: "valid_from_date_only",
			change: func(c *EntrySearchCriteria) {
				c.Query = ""
				c.FromDate = &from
			},
		},
		{
			name: "valid_to_date_only",
			change: func(c *EntrySearchCriteria) {
				c.Query = ""
				c.ToDate = &to
			},
		},
		{
			name: "valid_date_range",
			change: func(c *EntrySearchCriteria) {
				c.FromDate = &from
				c.ToDate = &to
			},
		},
		{
			name: "valid_metadata_key",
			change: func(c *EntrySearchCriteria) {
				c.Query = ""
				c.MetadataKey = searchTestPointer("mood")
			},
		},
		{
			name: "valid_metadata_key_and_value",
			change: func(c *EntrySearchCriteria) {
				c.MetadataKey = searchTestPointer("mood")
				c.MetadataValue = searchTestPointer("happy")
			},
		},
		{
			name: "valid_empty_metadata_value",
			change: func(c *EntrySearchCriteria) {
				c.MetadataKey = searchTestPointer("mood")
				c.MetadataValue = searchTestPointer("")
			},
		},
		{
			name: "valid_combined_filters",
			change: func(c *EntrySearchCriteria) {
				c.DiaryID = searchTestPointer(int64(15))
				c.FromDate = &from
				c.ToDate = &to
				c.MetadataKey = searchTestPointer("mood")
				c.MetadataValue = searchTestPointer("happy")
				c.Sort = SearchSortNewest
				c.Limit = 100
				c.Offset = 20
			},
		},
		{
			name: "no_search_criteria",
			change: func(c *EntrySearchCriteria) {
				c.Query = ""
			},
			wantErr: ErrInvalidSearchCriteria,
		},
		{
			name: "whitespace_only_query",
			change: func(c *EntrySearchCriteria) {
				c.Query = "   "
			},
			wantErr: ErrInvalidSearchCriteria,
		},
		{
			name: "maximum_query_length",
			change: func(c *EntrySearchCriteria) {
				c.Query = strings.Repeat("a", 200)
			},
		},
		{
			name: "query_too_long",
			change: func(c *EntrySearchCriteria) {
				c.Query = strings.Repeat("a", 201)
			},
			wantErr: ErrInvalidSearchQuery,
		},
		{
			name: "valid_unicode_query",
			change: func(c *EntrySearchCriteria) {
				c.Query = strings.Repeat("é", 200)
			},
		},
		{
			name: "invalid_utf8_query",
			change: func(c *EntrySearchCriteria) {
				c.Query = string([]byte{0xff})
			},
			wantErr: ErrInvalidSearchQuery,
		},
		{
			name: "zero_diary_id",
			change: func(c *EntrySearchCriteria) {
				c.DiaryID = searchTestPointer(int64(0))
			},
			wantErr: ErrInvalidDiaryID,
		},
		{
			name: "negative_diary_id",
			change: func(c *EntrySearchCriteria) {
				c.DiaryID = searchTestPointer(int64(-1))
			},
			wantErr: ErrInvalidDiaryID,
		},
		{
			name: "reversed_date_range",
			change: func(c *EntrySearchCriteria) {
				c.FromDate = &to
				c.ToDate = &from
			},
			wantErr: ErrInvalidSearchDateRange,
		},
		{
			name: "equal_date_boundaries",
			change: func(c *EntrySearchCriteria) {
				c.FromDate = &from
				c.ToDate = &from
			},
			wantErr: ErrInvalidSearchDateRange,
		},
		{
			name: "metadata_value_without_key",
			change: func(c *EntrySearchCriteria) {
				c.MetadataValue = searchTestPointer("happy")
			},
			wantErr: ErrInvalidMetadataFilter,
		},
		{
			name: "empty_metadata_key",
			change: func(c *EntrySearchCriteria) {
				c.MetadataKey = searchTestPointer("")
			},
			wantErr: ErrInvalidMetadataFilter,
		},
		{
			name: "metadata_key_too_long",
			change: func(c *EntrySearchCriteria) {
				c.MetadataKey = searchTestPointer(
					strings.Repeat("a", 101),
				)
			},
			wantErr: ErrInvalidMetadataFilter,
		},
		{
			name: "metadata_value_too_long",
			change: func(c *EntrySearchCriteria) {
				c.MetadataKey = searchTestPointer("mood")
				c.MetadataValue = searchTestPointer(
					strings.Repeat("a", 1001),
				)
			},
			wantErr: ErrInvalidMetadataFilter,
		},
		{
			name: "invalid_utf8_metadata_key",
			change: func(c *EntrySearchCriteria) {
				c.MetadataKey = searchTestPointer(
					string([]byte{0xff}),
				)
			},
			wantErr: ErrInvalidMetadataFilter,
		},
		{
			name: "invalid_utf8_metadata_value",
			change: func(c *EntrySearchCriteria) {
				c.MetadataKey = searchTestPointer("mood")
				c.MetadataValue = searchTestPointer(
					string([]byte{0xff}),
				)
			},
			wantErr: ErrInvalidMetadataFilter,
		},
		{
			name: "invalid_sort",
			change: func(c *EntrySearchCriteria) {
				c.Sort = SearchSort("random")
			},
			wantErr: ErrInvalidSearchSort,
		},
		{
			name: "relevance_without_text_query",
			change: func(c *EntrySearchCriteria) {
				c.Query = ""
				c.DiaryID = searchTestPointer(int64(15))
				c.Sort = SearchSortRelevance
			},
			wantErr: ErrInvalidSearchSort,
		},
		{
			name: "valid_oldest_sort",
			change: func(c *EntrySearchCriteria) {
				c.Sort = SearchSortOldest
			},
		},
		{
			name: "zero_limit",
			change: func(c *EntrySearchCriteria) {
				c.Limit = 0
			},
			wantErr: ErrInvalidPagination,
		},
		{
			name: "negative_limit",
			change: func(c *EntrySearchCriteria) {
				c.Limit = -1
			},
			wantErr: ErrInvalidPagination,
		},
		{
			name: "limit_above_maximum",
			change: func(c *EntrySearchCriteria) {
				c.Limit = 101
			},
			wantErr: ErrInvalidPagination,
		},
		{
			name: "negative_offset",
			change: func(c *EntrySearchCriteria) {
				c.Offset = -1
			},
			wantErr: ErrInvalidPagination,
		},
		{
			name: "maximum_pagination_values",
			change: func(c *EntrySearchCriteria) {
				c.Limit = 100
				c.Offset = 2147483647
			},
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			criteria := EntrySearchCriteria{
				Query: "Florida",
				Limit: DefaultSearchLimit,
			}

			if tt.change != nil {
				tt.change(&criteria)
			}

			criteria = criteria.Normalize()

			err := criteria.Validate()

			if !errors.Is(err, tt.wantErr) {
				t.Errorf(
					"expected error %v, got %v",
					tt.wantErr,
					err,
				)
			}
		})
	}
}

func TestEntrySearchCriteriaQueryLength(t *testing.T) {
	tests := []struct {
		name    string
		query   string
		wantErr error
	}{
		{
			name:    "one_character",
			query:   "F",
			wantErr: ErrInvalidSearchQuery,
		},
		{
			name:    "two_characters",
			query:   "Fl",
			wantErr: ErrInvalidSearchQuery,
		},
		{
			name:  "minimum_length",
			query: "Flo",
		},
		{
			name:  "partial_word",
			query: "Florid",
		},
		{
			name:  "internal_substring",
			query: "orid",
		},
		{
			name:  "multiple_partial_words",
			query: "Flor vac",
		},
		{
			name:  "unicode_minimum_length",
			query: "éàü",
		},
		{
			name:    "trimmed_query_too_short",
			query:   "  Fl  ",
			wantErr: ErrInvalidSearchQuery,
		},
		{
			name:  "trimmed_valid_query",
			query: "  Flo  ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			criteria := EntrySearchCriteria{
				Query: tt.query,
				Limit: DefaultSearchLimit,
			}.Normalize()

			err := criteria.Validate()

			if !errors.Is(err, tt.wantErr) {
				t.Errorf(
					"expected error %v, got %v",
					tt.wantErr,
					err,
				)
			}
		})
	}
}
