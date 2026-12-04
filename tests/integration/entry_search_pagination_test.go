//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"diary-api/internal/modules/diary/authorization"
	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/repository"
	"diary-api/tests/testutil"
)

const searchPaginationFixtureCount = 125

func TestEntrySearchPaginationIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	ownerID := insertSearchTestUser(
		t, ctx, db, "searchpaginationowner",
	)

	otherID := insertSearchTestUser(
		t, ctx, db, "searchpaginationother",
	)

	diaryID := insertSearchTestDiary(
		t, ctx, db,
		ownerID, "Pagination Journal", true,
	)

	otherDiaryID := insertSearchTestDiary(
		t, ctx, db,
		otherID, "Unrelated Journal", true,
	)

	repo := repository.NewEntrySearchRepository(db)

	baseTime := time.Date(
		2026, time.July, 1,
		12, 0, 0, 0, time.UTC,
	)

	insertedIDs := make(
		[]int64,
		0,
		searchPaginationFixtureCount,
	)

	// Create 125 authorized matching entries.
	for i := 0; i < searchPaginationFixtureCount; i++ {
		id := insertSearchTestEntry(
			t,
			ctx,
			db,
			diaryID,
			ownerID,
			"Juniper",
			"Identical pagination fixture",
			baseTime,
			false,
			`{"source":"pagination-test"}`,
		)

		insertedIDs = append(insertedIDs, id)
	}

	// Create authorized entries that do not match.
	for i := 0; i < 5; i++ {
		insertSearchTestEntry(
			t,
			ctx,
			db,
			diaryID,
			ownerID,
			"Mountain holiday",
			"Travel memories",
			baseTime,
			false,
			`{}`,
		)
	}

	// Create unauthorized matching entries.
	// These receive higher IDs than authorized entries.
	for i := 0; i < 10; i++ {
		insertSearchTestEntry(
			t,
			ctx,
			db,
			otherDiaryID,
			otherID,
			"Juniper",
			"Identical pagination fixture",
			baseTime,
			false,
			`{}`,
		)
	}

	// All matching entries have identical relevance
	// and occurrence timestamps.
	// Expected ordering is therefore ID DESC.
	expectedIDs := make(
		[]int64,
		0,
		len(insertedIDs),
	)

	for i := len(insertedIDs) - 1; i >= 0; i-- {
		expectedIDs = append(
			expectedIDs,
			insertedIDs[i],
		)
	}

	tests := []struct {
		name   string
		query  string
		limit  int32
		offset int32
		count  int
	}{
		{
			"single_record",
			"Juniper", 1, 0, 1,
		},
		{
			"default_page",
			"Juniper", 20, 0, 20,
		},
		{
			"second_page",
			"Juniper", 20, 20, 20,
		},
		{
			"third_page",
			"Juniper", 20, 40, 20,
		},
		{
			"arbitrary_offset",
			"Juniper", 10, 17, 10,
		},
		{
			"maximum_public_limit",
			"Juniper", 100, 0, 100,
		},
		{
			"internal_lookahead_limit",
			"Juniper", 101, 0, 101,
		},
		{
			"internal_lookahead_with_offset",
			"Juniper", 101, 20, 101,
		},
		{
			"maximum_limit_near_end",
			"Juniper", 100, 100, 25,
		},
		{
			"exact_final_page",
			"Juniper", 25, 100, 25,
		},
		{
			"partial_final_page",
			"Juniper", 20, 120, 5,
		},
		{
			"last_record",
			"Juniper", 1, 124, 1,
		},
		{
			"exact_exhaustion",
			"Juniper", 20, 125, 0,
		},
		{
			"beyond_exhaustion",
			"Juniper", 20, 200, 0,
		},
		{
			"maximum_offset",
			"Juniper", 20, 2147483647, 0,
		},
		{
			"no_matching_entries",
			"zzzzzzzz", 20, 0, 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := executePaginationSearch(
				t,
				ctx,
				repo,
				ownerID,
				tt.query,
				tt.limit,
				tt.offset,
			)

			if len(results) != tt.count {
				t.Fatalf(
					"limit=%d offset=%d: expected %d results, got %d",
					tt.limit,
					tt.offset,
					tt.count,
					len(results),
				)
			}

			wantIDs := []int64{}

			if tt.query == "Juniper" {
				wantIDs = expectedSearchPageIDs(
					expectedIDs,
					tt.limit,
					tt.offset,
				)
			}

			assertOrderedSearchResults(
				t,
				results,
				wantIDs,
			)

			for _, result := range results {
				if result.DiaryID != diaryID {
					t.Errorf(
						"unexpected diary ID: %d",
						result.DiaryID,
					)
				}

				if result.OwnerID != ownerID {
					t.Errorf(
						"unexpected owner ID: %d",
						result.OwnerID,
					)
				}

				if result.EffectivePermission !=
					authorization.PermissionOwner {
					t.Errorf(
						"unexpected permission: %s",
						result.EffectivePermission,
					)
				}
			}
		})
	}

	t.Run("complete_traversal", func(t *testing.T) {
		const pageSize int32 = 20

		allResults := make(
			[]*domain.EntrySearchResult,
			0,
			searchPaginationFixtureCount,
		)

		seen := make(map[int64]bool)

		for offset := int32(0); ; offset += pageSize {
			results := executePaginationSearch(
				t,
				ctx,
				repo,
				ownerID,
				"Juniper",
				pageSize,
				offset,
			)

			wantIDs := expectedSearchPageIDs(
				expectedIDs,
				pageSize,
				offset,
			)

			assertOrderedSearchResults(
				t,
				results,
				wantIDs,
			)

			if len(results) == 0 {
				break
			}

			for _, result := range results {
				if seen[result.ID] {
					t.Fatalf(
						"duplicate entry across pages: %d",
						result.ID,
					)
				}

				seen[result.ID] = true

				allResults = append(
					allResults,
					result,
				)
			}
		}

		assertOrderedSearchResults(
			t,
			allResults,
			expectedIDs,
		)
	})

	t.Run("overlapping_pages", func(t *testing.T) {
		first := executePaginationSearch(
			t, ctx, repo, ownerID,
			"Juniper", 20, 0,
		)

		second := executePaginationSearch(
			t, ctx, repo, ownerID,
			"Juniper", 20, 10,
		)

		if len(first) != 20 || len(second) != 20 {
			t.Fatalf(
				"expected two full pages, got %d and %d",
				len(first),
				len(second),
			)
		}

		for i := 0; i < 10; i++ {
			if first[i+10].ID != second[i].ID {
				t.Errorf(
					"overlap mismatch at index %d: %d != %d",
					i,
					first[i+10].ID,
					second[i].ID,
				)
			}
		}
	})

	t.Run("repeated_page_is_stable", func(t *testing.T) {
		wantIDs := expectedSearchPageIDs(
			expectedIDs,
			20,
			40,
		)

		for i := 0; i < 5; i++ {
			results := executePaginationSearch(
				t, ctx, repo, ownerID,
				"Juniper", 20, 40,
			)

			assertOrderedSearchResults(
				t,
				results,
				wantIDs,
			)
		}
	})
}

// executePaginationSearch deliberately distinguishes
// public request validation from internal repository
// pagination.
func executePaginationSearch(
	t *testing.T,
	ctx context.Context,
	repo *repository.EntrySearchRepository,
	userID int64,
	query string,
	limit int32,
	offset int32,
) []*domain.EntrySearchResult {
	t.Helper()

	criteria := domain.EntrySearchCriteria{
		Query:  query,
		Limit:  limit,
		Offset: offset,
	}.Normalize()

	if limit == domain.MaxSearchLimit+1 {
		// Validate the corresponding public request.
		// The extra record is an internal repository
		// lookahead, not a public API limit.
		publicCriteria := criteria
		publicCriteria.Limit = domain.MaxSearchLimit

		if err := publicCriteria.Validate(); err != nil {
			t.Fatalf(
				"invalid public search criteria: %v",
				err,
			)
		}
	} else {
		if err := criteria.Validate(); err != nil {
			t.Fatalf(
				"invalid pagination criteria: %v",
				err,
			)
		}
	}

	results, err := repo.SearchText(
		ctx,
		userID,
		criteria,
	)

	if err != nil {
		t.Fatalf(
			"pagination search failed: limit=%d offset=%d: %v",
			limit,
			offset,
			err,
		)
	}

	if results == nil {
		t.Fatal("expected non-nil result slice")
	}

	return results
}

func expectedSearchPageIDs(
	ids []int64,
	limit int32,
	offset int32,
) []int64 {
	start := int64(offset)

	if start >= int64(len(ids)) {
		return []int64{}
	}

	end := start + int64(limit)

	if end > int64(len(ids)) {
		end = int64(len(ids))
	}

	return ids[int(start):int(end)]
}
