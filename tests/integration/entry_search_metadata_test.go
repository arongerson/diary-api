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

func TestEntrySearchMetadataFilteringIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	actorID := insertSearchTestUser(
		t, ctx, db, "metadatauser",
	)

	otherID := insertSearchTestUser(
		t, ctx, db, "metadataother",
	)

	travelDiary := insertSearchTestDiary(
		t, ctx, db, actorID, "Travel", true,
	)

	personalDiary := insertSearchTestDiary(
		t, ctx, db, actorID, "Personal", true,
	)

	otherDiary := insertSearchTestDiary(
		t, ctx, db, otherID, "Unrelated", true,
	)

	base := time.Date(
		2026, time.July, 1,
		12, 0, 0, 0, time.UTC,
	)

	e1 := insertSearchTestEntry(
		t, ctx, db,
		travelDiary, actorID,
		"Florida vacation",
		"Visiting Miami",
		base,
		false,
		`{
			"country":"USA",
			"weather":"Sunny",
			"activity":"Vacation"
		}`,
	)

	e2 := insertSearchTestEntry(
		t, ctx, db,
		travelDiary, actorID,
		"Tanzania safari",
		"Visiting Serengeti",
		base.AddDate(0, 0, 1),
		false,
		`{
			"country":"Tanzania",
			"weather":"Sunny",
			"activity":"Safari"
		}`,
	)

	e3 := insertSearchTestEntry(
		t, ctx, db,
		personalDiary, actorID,
		"Dinner with friends",
		"An enjoyable evening",
		base.AddDate(0, 0, 2),
		false,
		`{
			"activity":"Dinner",
			"companions":"Friends",
			"notes":""
		}`,
	)

	e4 := insertSearchTestEntry(
		t, ctx, db,
		travelDiary, actorID,
		"Chicago weekend",
		"A family vacation",
		base.AddDate(0, 0, 3),
		true,
		`{
			"country":"USA",
			"weather":"Cloudy",
			"activity":"Vacation",
			"trip.type":"Family"
		}`,
	)

	// Must never appear in the actor's search results.
	insertSearchTestEntry(
		t, ctx, db,
		otherDiary, otherID,
		"Florida vacation",
		"Unrelated user's entry",
		base.AddDate(0, 0, 4),
		false,
		`{
			"country":"USA",
			"weather":"Sunny"
		}`,
	)

	repo := repository.NewEntrySearchRepository(db)

	ptr := func(value string) *string {
		return &value
	}

	fromDate := base.AddDate(0, 0, 1)

	tests := []struct {
		name     string
		criteria domain.EntrySearchCriteria
		want     []int64
	}{
		{
			name: "key_exists",
			criteria: domain.EntrySearchCriteria{
				MetadataKey: ptr("country"),
			},
			want: []int64{e4, e2, e1},
		},
		{
			name: "exact_key_value",
			criteria: domain.EntrySearchCriteria{
				MetadataKey:   ptr("country"),
				MetadataValue: ptr("USA"),
			},
			want: []int64{e4, e1},
		},
		{
			name: "multiple_matching_entries",
			criteria: domain.EntrySearchCriteria{
				MetadataKey:   ptr("weather"),
				MetadataValue: ptr("Sunny"),
			},
			want: []int64{e2, e1},
		},
		{
			name: "missing_key",
			criteria: domain.EntrySearchCriteria{
				MetadataKey: ptr("temperature"),
			},
			want: []int64{},
		},
		{
			name: "missing_value",
			criteria: domain.EntrySearchCriteria{
				MetadataKey:   ptr("country"),
				MetadataValue: ptr("Canada"),
			},
			want: []int64{},
		},
		{
			name: "case_sensitive_key",
			criteria: domain.EntrySearchCriteria{
				MetadataKey: ptr("Country"),
			},
			want: []int64{},
		},
		{
			name: "case_sensitive_value",
			criteria: domain.EntrySearchCriteria{
				MetadataKey:   ptr("country"),
				MetadataValue: ptr("usa"),
			},
			want: []int64{},
		},
		{
			name: "empty_metadata_value",
			criteria: domain.EntrySearchCriteria{
				MetadataKey:   ptr("notes"),
				MetadataValue: ptr(""),
			},
			want: []int64{e3},
		},
		{
			name: "literal_key_with_dot",
			criteria: domain.EntrySearchCriteria{
				MetadataKey: ptr("trip.type"),
			},
			want: []int64{e4},
		},
		{
			name: "combined_with_text",
			criteria: domain.EntrySearchCriteria{
				Query:         "Florida",
				MetadataKey:   ptr("activity"),
				MetadataValue: ptr("Vacation"),
			},
			want: []int64{e1},
		},
		{
			name: "combined_with_diary",
			criteria: domain.EntrySearchCriteria{
				DiaryID:     &personalDiary,
				MetadataKey: ptr("activity"),
			},
			want: []int64{e3},
		},
		{
			name: "combined_with_date",
			criteria: domain.EntrySearchCriteria{
				FromDate:    &fromDate,
				MetadataKey: ptr("country"),
			},
			want: []int64{e4, e2},
		},
		{
			name: "pagination",
			criteria: domain.EntrySearchCriteria{
				MetadataKey: ptr("country"),
				Limit:       1,
				Offset:      1,
			},
			want: []int64{e2},
		},
		{
			name: "inaccessible_diary",
			criteria: domain.EntrySearchCriteria{
				DiaryID:     &otherDiary,
				MetadataKey: ptr("country"),
			},
			want: []int64{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			criteria := tt.criteria

			if criteria.Limit == 0 {
				criteria.Limit = domain.DefaultSearchLimit
			}

			criteria.Sort = domain.SearchSortNewest
			criteria = criteria.Normalize()

			results, err := repo.Search(
				ctx,
				actorID,
				criteria,
			)

			if err != nil {
				t.Fatal(err)
			}

			assertOrderedSearchResults(
				t,
				results,
				tt.want,
			)
		})
	}
}
