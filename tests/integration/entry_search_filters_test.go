//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/repository"
	"diary-api/tests/testutil"
)

func TestEntrySearchFiltersIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	fixture := createSearchExecutionFixture(t, ctx, db)

	repo := repository.NewEntrySearchRepository(db)

	travelDiary := fixture.travelDiary
	personalDiary := fixture.personalDiary
	otherDiary := fixture.otherDiary

	july1 := time.Date(
		2026, time.July, 1,
		0, 0, 0, 0, time.UTC,
	)

	july2 := july1.AddDate(0, 0, 1)
	july3 := july1.AddDate(0, 0, 2)
	july4 := july1.AddDate(0, 0, 3)
	july5 := july1.AddDate(0, 0, 4)
	july7 := july1.AddDate(0, 0, 6)

	tests := []struct {
		name     string
		criteria domain.EntrySearchCriteria
		want     []string
	}{
		{
			name: "specific_diary",
			criteria: domain.EntrySearchCriteria{
				DiaryID: &travelDiary,
				Sort:    domain.SearchSortNewest,
			},
			want: []string{"S4", "S3", "S2", "S1"},
		},
		{
			name: "single_calendar_day",
			criteria: domain.EntrySearchCriteria{
				FromDate: &july2,
				ToDate:   &july3,
				Sort:     domain.SearchSortNewest,
			},
			want: []string{"S5", "S2"},
		},
		{
			name: "date_range_across_diaries",
			criteria: domain.EntrySearchCriteria{
				FromDate: &july1,
				ToDate:   &july4,
				Sort:     domain.SearchSortNewest,
			},
			want: []string{"S3", "S5", "S2", "S1"},
		},
		{
			name: "text_and_diary",
			criteria: domain.EntrySearchCriteria{
				Query:   "Florida",
				DiaryID: &travelDiary,
				Sort:    domain.SearchSortNewest,
			},
			want: []string{"S4", "S2", "S1"},
		},
		{
			name: "text_and_date_range",
			criteria: domain.EntrySearchCriteria{
				Query:    "Florida",
				FromDate: &july1,
				ToDate:   &july4,
				Sort:     domain.SearchSortNewest,
			},
			want: []string{"S5", "S2", "S1"},
		},
		{
			name: "text_diary_and_date_range",
			criteria: domain.EntrySearchCriteria{
				Query:    "Florida",
				DiaryID:  &travelDiary,
				FromDate: &july1,
				ToDate:   &july4,
				Sort:     domain.SearchSortNewest,
			},
			want: []string{"S2", "S1"},
		},
		{
			name: "oldest_first",
			criteria: domain.EntrySearchCriteria{
				DiaryID: &travelDiary,
				Sort:    domain.SearchSortOldest,
			},
			want: []string{"S1", "S2", "S3", "S4"},
		},
		{
			name: "no_matching_text",
			criteria: domain.EntrySearchCriteria{
				Query:   "Antarctica",
				DiaryID: &travelDiary,
			},
			want: []string{},
		},
		{
			name: "no_matching_dates",
			criteria: domain.EntrySearchCriteria{
				DiaryID:  &travelDiary,
				FromDate: &july5,
				ToDate:   &july7,
			},
			want: []string{},
		},
		{
			name: "inaccessible_diary",
			criteria: domain.EntrySearchCriteria{
				Query:   "Florida",
				DiaryID: &otherDiary,
			},
			want: []string{},
		},
		{
			name: "owner_can_find_private_entry",
			criteria: domain.EntrySearchCriteria{
				Query:   "Florida",
				DiaryID: &personalDiary,
				Sort:    domain.SearchSortNewest,
			},
			want: []string{"S6", "S5"},
		},
		{
			name: "filtered_pagination",
			criteria: domain.EntrySearchCriteria{
				Query:   "Florida",
				DiaryID: &travelDiary,
				Sort:    domain.SearchSortNewest,
				Limit:   1,
				Offset:  1,
			},
			want: []string{"S2"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			criteria := tt.criteria

			if criteria.Limit == 0 {
				criteria.Limit = domain.DefaultSearchLimit
			}

			criteria = criteria.Normalize()

			if err := criteria.Validate(); err != nil {
				t.Fatalf("invalid criteria: %v", err)
			}

			results, err := repo.Search(
				ctx,
				fixture.actorID,
				criteria,
			)

			if err != nil {
				t.Fatal(err)
			}

			wantIDs := make([]int64, 0, len(tt.want))

			for _, ref := range tt.want {
				id, exists := fixture.entries[ref]

				if !exists {
					t.Fatalf(
						"unknown fixture entry: %s",
						ref,
					)
				}

				wantIDs = append(wantIDs, id)
			}

			assertOrderedSearchResults(
				t,
				results,
				wantIDs,
			)
		})
	}
}
