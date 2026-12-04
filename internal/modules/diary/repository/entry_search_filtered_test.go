package repository

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/search"
)

func filteredSearchTestPointer[T any](value T) *T {
	return &value
}

func TestPrepareFilteredSearchParametersValidation(
	t *testing.T,
) {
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
			name:   "no_search_criteria",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.Query = ""
			},
			wantErr: domain.ErrInvalidSearchCriteria,
		},
		{
			name:   "whitespace_without_filters",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.Query = "   "
			},
			wantErr: domain.ErrInvalidSearchCriteria,
		},
		{
			name:   "query_too_short",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.Query = "ab"
			},
			wantErr: domain.ErrInvalidSearchQuery,
		},
		{
			name:   "query_too_long",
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
			name:   "invalid_utf8",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.Query = "abc\xff"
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
			name:   "zero_diary_id",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.DiaryID =
					filteredSearchTestPointer(int64(0))
			},
			wantErr: domain.ErrInvalidDiaryID,
		},
		{
			name:   "negative_diary_id",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.DiaryID =
					filteredSearchTestPointer(int64(-1))
			},
			wantErr: domain.ErrInvalidDiaryID,
		},
		{
			name:   "invalid_date_range",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				from := time.Date(
					2026, 7, 2,
					0, 0, 0, 0,
					time.UTC,
				)

				to := from.Add(-time.Hour)

				c.FromDate = &from
				c.ToDate = &to
			},
			wantErr: domain.ErrInvalidSearchDateRange,
		},
		{
			name:   "equal_date_boundaries",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				value := time.Date(
					2026, 7, 1,
					0, 0, 0, 0,
					time.UTC,
				)

				c.FromDate = &value
				c.ToDate = &value
			},
			wantErr: domain.ErrInvalidSearchDateRange,
		},
		{
			name:   "unsupported_sort",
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
				c.DiaryID =
					filteredSearchTestPointer(int64(12))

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
				c.MetadataValue =
					filteredSearchTestPointer("sunny")
			},
			wantErr: domain.ErrInvalidMetadataFilter,
		},
		{
			name:   "empty_metadata_key",
			userID: 42,
			modify: func(c *domain.EntrySearchCriteria) {
				c.MetadataKey =
					filteredSearchTestPointer("")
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

			params, err :=
				prepareFilteredSearchParameters(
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

			if params != (filteredSearchParameters{}) {
				t.Errorf(
					"expected zero parameters on failure, got %+v",
					params,
				)
			}
		})
	}
}

func TestPrepareFilteredSearchParametersText(
	t *testing.T,
) {
	tests := []struct {
		name     string
		query    string
		natural  string
		boolean  string
		phrase   string
		patterns string
	}{
		{
			name:     "single_term",
			query:    "Florida",
			natural:  "Florida",
			boolean:  "Florida*",
			phrase:   "%Florida%",
			patterns: `["%Florida%"]`,
		},
		{
			name:     "trimmed_query",
			query:    "  Florida  ",
			natural:  "Florida",
			boolean:  "Florida*",
			phrase:   "%Florida%",
			patterns: `["%Florida%"]`,
		},
		{
			name:     "multiple_terms",
			query:    "Florida vacation",
			natural:  "Florida vacation",
			boolean:  "Florida* vacation*",
			phrase:   "%Florida vacation%",
			patterns: `["%Florida%","%vacation%"]`,
		},
		{
			name:     "literal_percent",
			query:    "100%",
			natural:  "100%",
			boolean:  "100*",
			phrase:   "%100!%%",
			patterns: `["%100!%%"]`,
		},
		{
			name:     "literal_underscore",
			query:    "user_name",
			natural:  "user_name",
			boolean:  "user* name*",
			phrase:   "%user!_name%",
			patterns: `["%user!_name%"]`,
		},
		{
			name:     "literal_escape_character",
			query:    "wow!",
			natural:  "wow!",
			boolean:  "wow*",
			phrase:   "%wow!!%",
			patterns: `["%wow!!%"]`,
		},
		{
			name:     "punctuation_only",
			query:    "!!!",
			natural:  "!!!",
			boolean:  "",
			phrase:   "%!!!!!!%",
			patterns: `["%!!!!!!%"]`,
		},
		{
			name:     "unicode_query",
			query:    "Tanzania café",
			natural:  "Tanzania café",
			boolean:  "Tanzania* café*",
			phrase:   "%Tanzania café%",
			patterns: `["%Tanzania%","%café%"]`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params, err :=
				prepareFilteredSearchParameters(
					42,
					domain.EntrySearchCriteria{
						Query: tt.query,
						Limit: 20,
					},
				)

			if err != nil {
				t.Fatal(err)
			}

			want := filteredSearchParameters{
				NaturalQuery:  tt.natural,
				BooleanQuery:  tt.boolean,
				PhrasePattern: tt.phrase,
				UserID:        42,
				PatternsJSON:  tt.patterns,
				Sort:          domain.SearchSortRelevance,
				Limit:         20,
			}

			if params != want {
				t.Errorf(
					"expected %+v, got %+v",
					want,
					params,
				)
			}
		})
	}
}

func TestPrepareFilteredSearchParametersWithoutText(
	t *testing.T,
) {
	diaryID := int64(12)

	from := time.Date(
		2026, 7, 1,
		0, 0, 0, 0,
		time.UTC,
	)

	to := from.Add(24 * time.Hour)

	tests := []struct {
		name    string
		query   string
		diaryID *int64
		from    *time.Time
		to      *time.Time
		sort    domain.SearchSort
	}{
		{
			name:    "diary_only",
			diaryID: &diaryID,
		},
		{
			name: "from_date_only",
			from: &from,
		},
		{
			name: "to_date_only",
			to:   &to,
		},
		{
			name: "date_range_only",
			from: &from,
			to:   &to,
		},
		{
			name:    "diary_and_date_range",
			diaryID: &diaryID,
			from:    &from,
			to:      &to,
		},
		{
			name:    "whitespace_with_diary",
			query:   "   ",
			diaryID: &diaryID,
		},
		{
			name:    "oldest_sort",
			diaryID: &diaryID,
			sort:    domain.SearchSortOldest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params, err :=
				prepareFilteredSearchParameters(
					42,
					domain.EntrySearchCriteria{
						Query:    tt.query,
						DiaryID:  tt.diaryID,
						FromDate: tt.from,
						ToDate:   tt.to,
						Sort:     tt.sort,
						Limit:    20,
					},
				)

			if err != nil {
				t.Fatal(err)
			}

			expectedSort := tt.sort

			if expectedSort == "" {
				expectedSort = domain.SearchSortNewest
			}

			want := filteredSearchParameters{
				UserID:       42,
				PatternsJSON: `[]`,
				DiaryID:      tt.diaryID,
				FromDate:     tt.from,
				ToDate:       tt.to,
				Sort:         expectedSort,
				Limit:        20,
			}

			if !reflect.DeepEqual(params, want) {
				t.Errorf(
					"expected %+v, got %+v",
					want,
					params,
				)
			}
		})
	}
}

func TestPrepareFilteredSearchParametersPagination(
	t *testing.T,
) {
	tests := []struct {
		name   string
		limit  int32
		offset int32
	}{
		{
			name:  "minimum_limit",
			limit: 1,
		},
		{
			name:  "default_limit",
			limit: domain.DefaultSearchLimit,
		},
		{
			name:  "maximum_public_limit",
			limit: domain.MaxSearchLimit,
		},
		{
			name:  "internal_lookahead_limit",
			limit: domain.MaxSearchLimit + 1,
		},
		{
			name:   "lookahead_with_offset",
			limit:  domain.MaxSearchLimit + 1,
			offset: 100,
		},
		{
			name:   "maximum_offset",
			limit:  20,
			offset: 2147483647,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params, err :=
				prepareFilteredSearchParameters(
					42,
					domain.EntrySearchCriteria{
						Query:  "Florida",
						Limit:  tt.limit,
						Offset: tt.offset,
					},
				)

			if err != nil {
				t.Fatal(err)
			}

			if params.Limit != tt.limit {
				t.Errorf(
					"expected limit %d, got %d",
					tt.limit,
					params.Limit,
				)
			}

			if params.Offset != tt.offset {
				t.Errorf(
					"expected offset %d, got %d",
					tt.offset,
					params.Offset,
				)
			}
		})
	}
}

func TestPrepareFilteredSearchParametersUTC(
	t *testing.T,
) {
	location := time.FixedZone(
		"UTC+03",
		3*60*60,
	)

	from := time.Date(
		2026, 7, 1,
		12, 30, 15,
		123456000,
		location,
	)

	to := from.Add(time.Hour)

	criteria := domain.EntrySearchCriteria{
		FromDate: &from,
		ToDate:   &to,
		Limit:    20,
	}

	params, err :=
		prepareFilteredSearchParameters(
			42,
			criteria,
		)

	if err != nil {
		t.Fatal(err)
	}

	if params.FromDate == nil ||
		params.ToDate == nil {

		t.Fatal("expected both date boundaries")
	}

	if params.FromDate.Location() != time.UTC ||
		params.ToDate.Location() != time.UTC {

		t.Error("expected UTC date boundaries")
	}

	if !params.FromDate.Equal(from) {
		t.Error("from date instant changed")
	}

	if !params.ToDate.Equal(to) {
		t.Error("to date instant changed")
	}

	if params.FromDate.Nanosecond() != 123456000 {
		t.Error("microsecond precision was lost")
	}

	if from.Location() != location ||
		to.Location() != location {

		t.Error("original dates were modified")
	}
}

func TestFilteredSearchParametersArgumentOrder(
	t *testing.T,
) {
	diaryID := int64(12)

	from := time.Date(
		2026, 7, 1,
		0, 0, 0, 0,
		time.UTC,
	)

	to := from.Add(24 * time.Hour)

	params, err :=
		prepareFilteredSearchParameters(
			42,
			domain.EntrySearchCriteria{
				Query:    "Florida vacation",
				DiaryID:  &diaryID,
				FromDate: &from,
				ToDate:   &to,
				Sort:     domain.SearchSortOldest,
				Limit:    101,
				Offset:   20,
			},
		)

	if err != nil {
		t.Fatal(err)
	}

	want := []any{
		"Florida vacation",
		"Florida* vacation*",
		"%Florida vacation%",
		"%Florida vacation%",
		int64(42),
		`["%Florida%","%vacation%"]`,
		&diaryID,
		&from,
		&to,
		"oldest",
		(*string)(nil), // MetadataKey
		(*string)(nil), // MetadataValue
		int32(101),
		int32(20),
	}

	actual := params.args()

	if len(actual) != 14 {
		t.Fatalf(
			"expected 14 arguments, got %d",
			len(actual),
		)
	}

	for i := range want {
		if !reflect.DeepEqual(actual[i], want[i]) {
			t.Errorf(
				"argument %d: expected %v (%T), got %v (%T)",
				i+1,
				want[i],
				want[i],
				actual[i],
				actual[i],
			)
		}
	}
}

func TestFilteredSearchParametersNullableArguments(
	t *testing.T,
) {
	params, err :=
		prepareFilteredSearchParameters(
			42,
			domain.EntrySearchCriteria{
				Query: "Florida",
				Limit: 20,
			},
		)

	if err != nil {
		t.Fatal(err)
	}

	args := params.args()

	if len(args) != 14 {
		t.Fatalf(
			"expected 14 arguments, got %d",
			len(args),
		)
	}

	if value, ok := args[10].(*string); !ok || value != nil {
		t.Errorf("expected nil metadata key, got %v", args[10])
	}

	if value, ok := args[11].(*string); !ok || value != nil {
		t.Errorf("expected nil metadata value, got %v", args[11])
	}

	if args[6] != (*int64)(nil) {
		t.Error("expected nil diary ID")
	}

	if args[7] != (*time.Time)(nil) {
		t.Error("expected nil from date")
	}

	if args[8] != (*time.Time)(nil) {
		t.Error("expected nil to date")
	}
}

func TestPrepareFilteredSearchParametersDoesNotMutateCriteria(
	t *testing.T,
) {
	criteria := domain.EntrySearchCriteria{
		Query: "  Florida  ",
		Limit: domain.MaxSearchLimit + 1,
	}

	original := criteria

	params, err :=
		prepareFilteredSearchParameters(
			42,
			criteria,
		)

	if err != nil {
		t.Fatal(err)
	}

	if criteria != original {
		t.Error("original criteria were modified")
	}

	if params.NaturalQuery != "Florida" {
		t.Error("expected normalized query")
	}

	if params.Sort != domain.SearchSortRelevance {
		t.Error("expected default relevance sorting")
	}

	if params.Limit != domain.MaxSearchLimit+1 {
		t.Error("lookahead limit was not preserved")
	}
}
