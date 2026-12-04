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

func TestEntrySearchRankingIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	ownerID := insertSearchTestUser(
		t, ctx, db, "searchrankingowner",
	)

	diaryID := insertSearchTestDiary(
		t, ctx, db,
		ownerID, "Ranking Journal", true,
	)

	repo := repository.NewEntrySearchRepository(db)

	baseTime := time.Date(
		2026, time.July, 1,
		12, 0, 0, 0, time.UTC,
	)

	fixtures := []struct {
		ref         string
		title       string
		description string
	}{
		{
			"R1",
			"Evergreen",
			"Evergreen",
		},
		{
			"R2",
			"Evergreen",
			"Travel memories",
		},
		{
			"R3",
			"Travel memories",
			"Evergreen",
		},
		{
			"R4",
			"Evergreenforest",
			"Travel memories",
		},
		{
			"R5",
			"Travel memories",
			"Evergreenforest",
		},
		{
			"R6",
			"Myevergreen",
			"Travel memories",
		},
		{
			"R7",
			"Travel memories",
			"Myevergreen",
		},
		{
			"R8",
			"Mountain holiday",
			"Travel memories",
		},
	}

	ids := make(map[string]int64)

	for i, fixture := range fixtures {
		ids[fixture.ref] = insertSearchTestEntry(
			t,
			ctx,
			db,
			diaryID,
			ownerID,
			fixture.title,
			fixture.description,
			baseTime.Add(time.Duration(i)*time.Hour),
			false,
			`{}`,
		)
	}

	tests := []struct {
		name  string
		query string
		want  []string
	}{
		{
			name:  "complete_relevance_order",
			query: "Evergreen",
			want: []string{
				"R1", "R2", "R3",
				"R4", "R5", "R6", "R7",
			},
		},
		{
			name:  "case_insensitive_relevance_order",
			query: "EVERGREEN",
			want: []string{
				"R1", "R2", "R3",
				"R4", "R5", "R6", "R7",
			},
		},
		{
			name:  "lowercase_relevance_order",
			query: "evergreen",
			want: []string{
				"R1", "R2", "R3",
				"R4", "R5", "R6", "R7",
			},
		},
		{
			name:  "prefix_relevance_order",
			query: "Ever",
			want: []string{
				"R1", "R4", "R2",
				"R5", "R3", "R6", "R7",
			},
		},
		{
			name:  "internal_substring_relevance_order",
			query: "green",
			want: []string{
				"R1", "R6", "R4", "R2",
				"R7", "R5", "R3",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := executeAuthorizationSearch(
				t,
				ctx,
				repo,
				ownerID,
				tt.query,
				100,
				0,
			)

			wantIDs := make([]int64, 0, len(tt.want))

			for _, ref := range tt.want {
				wantIDs = append(wantIDs, ids[ref])
			}

			assertOrderedSearchResults(
				t,
				results,
				wantIDs,
			)
		})
	}
}

func TestEntrySearchTieBreakingIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	ownerID := insertSearchTestUser(
		t, ctx, db, "searchtieowner",
	)

	diaryID := insertSearchTestDiary(
		t, ctx, db,
		ownerID, "Tie Breaking Journal", true,
	)

	repo := repository.NewEntrySearchRepository(db)

	baseTime := time.Date(
		2026, time.July, 1,
		12, 0, 0, 0, time.UTC,
	)

	insert := func(occurredAt time.Time) int64 {
		t.Helper()

		return insertSearchTestEntry(
			t,
			ctx,
			db,
			diaryID,
			ownerID,
			"Magnolia",
			"Identical description",
			occurredAt,
			false,
			`{}`,
		)
	}

	newerTime := baseTime.Add(24 * time.Hour)

	newerFirst := insert(newerTime)
	newerSecond := insert(newerTime)

	olderFirst := insert(baseTime)
	olderSecond := insert(baseTime)

	oldest := insert(
		baseTime.Add(-24 * time.Hour),
	)

	wantIDs := []int64{
		newerSecond,
		newerFirst,
		olderSecond,
		olderFirst,
		oldest,
	}

	t.Run("timestamp_and_id_tie_breaking", func(t *testing.T) {
		results := executeAuthorizationSearch(
			t,
			ctx,
			repo,
			ownerID,
			"Magnolia",
			100,
			0,
		)

		assertOrderedSearchResults(
			t, results, wantIDs,
		)
	})

	t.Run("stable_order_across_repeated_searches", func(t *testing.T) {
		for i := 0; i < 10; i++ {
			results := executeAuthorizationSearch(
				t,
				ctx,
				repo,
				ownerID,
				"Magnolia",
				100,
				0,
			)

			assertOrderedSearchResults(
				t, results, wantIDs,
			)
		}
	})

	t.Run("first_result_is_highest_ranked", func(t *testing.T) {
		results := executeAuthorizationSearch(
			t,
			ctx,
			repo,
			ownerID,
			"Magnolia",
			1,
			0,
		)

		assertOrderedSearchResults(
			t,
			results,
			[]int64{newerSecond},
		)
	})
}

func assertOrderedSearchResults(
	t *testing.T,
	results []*domain.EntrySearchResult,
	wantIDs []int64,
) {
	t.Helper()

	if results == nil {
		t.Fatal("expected non-nil search results")
	}

	gotIDs := make([]int64, 0, len(results))

	for i, result := range results {
		if result == nil {
			t.Fatalf(
				"unexpected nil result at position %d",
				i,
			)
		}

		gotIDs = append(gotIDs, result.ID)

		t.Logf(
			"position=%d id=%d title=%q description=%q occurredAt=%s",
			i+1,
			result.ID,
			result.Title,
			result.Description,
			result.OccurredAt.Format(time.RFC3339Nano),
		)
	}

	if len(gotIDs) != len(wantIDs) {
		t.Fatalf(
			"expected ordered IDs %v, got %v",
			wantIDs,
			gotIDs,
		)
	}

	for i := range wantIDs {
		if gotIDs[i] != wantIDs[i] {
			t.Fatalf(
				"incorrect ranking at position %d: expected ID %d, got %d; expected order=%v actual order=%v",
				i+1,
				wantIDs[i],
				gotIDs[i],
				wantIDs,
				gotIDs,
			)
		}
	}
}
