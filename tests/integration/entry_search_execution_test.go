//go:build integration

package integration

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"
	"time"

	"diary-api/internal/modules/diary/authorization"
	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/repository"
	"diary-api/tests/testutil"
)

type searchExecutionFixture struct {
	actorID       int64
	otherID       int64
	travelDiary   int64
	personalDiary int64
	otherDiary    int64

	entries map[string]int64
	base    time.Time
}

func searchExecutionPointer[T any](value T) *T {
	return &value
}

func createSearchExecutionFixture(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
) searchExecutionFixture {
	t.Helper()

	fixture := searchExecutionFixture{
		entries: make(map[string]int64),
		base: time.Date(
			2026, time.July, 1,
			12, 0, 0, 123456000,
			time.UTC,
		),
	}

	fixture.actorID = insertSearchTestUser(
		t, ctx, db,
		"searchexecutionactor",
	)

	fixture.otherID = insertSearchTestUser(
		t, ctx, db,
		"searchexecutionother",
	)

	fixture.travelDiary = insertSearchTestDiary(
		t, ctx, db,
		fixture.actorID,
		"Travel Journal",
		true,
	)

	fixture.personalDiary = insertSearchTestDiary(
		t, ctx, db,
		fixture.actorID,
		"Personal Journal",
		true,
	)

	fixture.otherDiary = insertSearchTestDiary(
		t, ctx, db,
		fixture.otherID,
		"Unrelated Journal",
		true,
	)

	entries := []struct {
		ref         string
		diaryID     int64
		ownerID     int64
		title       string
		description string
		dayOffset   int
		isPrivate   bool
	}{
		{
			"S1",
			fixture.travelDiary,
			fixture.actorID,
			"Florida vacation",
			"We visited Miami.",
			0,
			false,
		},
		{
			"S2",
			fixture.travelDiary,
			fixture.actorID,
			"Florida wildlife",
			"We saw alligators.",
			1,
			false,
		},
		{
			"S3",
			fixture.travelDiary,
			fixture.actorID,
			"Tanzania safari",
			"We visited Serengeti.",
			2,
			false,
		},
		{
			"S4",
			fixture.travelDiary,
			fixture.actorID,
			"Florida memories",
			"Remembering our trip.",
			3,
			false,
		},
		{
			"S5",
			fixture.personalDiary,
			fixture.actorID,
			"Florida notes",
			"Personal travel notes.",
			1,
			false,
		},
		{
			"S6",
			fixture.personalDiary,
			fixture.actorID,
			"Private Florida plans",
			"Planning another trip.",
			4,
			true,
		},
		{
			"S7",
			fixture.otherDiary,
			fixture.otherID,
			"Florida vacation",
			"Unrelated user's entry.",
			5,
			false,
		},
	}

	for _, entry := range entries {
		fixture.entries[entry.ref] =
			insertSearchTestEntry(
				t,
				ctx,
				db,
				entry.diaryID,
				entry.ownerID,
				entry.title,
				entry.description,
				fixture.base.AddDate(
					0, 0, entry.dayOffset,
				),
				entry.isPrivate,
				`{"source":"execution-test"}`,
			)
	}

	return fixture
}

func TestEntrySearchExecutionIntegration(
	t *testing.T,
) {
	db := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	fixture := createSearchExecutionFixture(
		t, ctx, db,
	)

	repo := repository.NewEntrySearchRepository(db)

	from := fixture.base.AddDate(0, 0, 1)
	to := fixture.base.AddDate(0, 0, 3)

	tests := []struct {
		name     string
		criteria domain.EntrySearchCriteria
		want     []string
	}{
		{
			name: "text_only_newest",
			criteria: domain.EntrySearchCriteria{
				Query: "Florida",
				Sort:  domain.SearchSortNewest,
			},
			want: []string{
				"S6", "S4", "S5", "S2", "S1",
			},
		},
		{
			name: "partial_text_oldest",
			criteria: domain.EntrySearchCriteria{
				Query: "Florid",
				Sort:  domain.SearchSortOldest,
			},
			want: []string{
				"S1", "S2", "S5", "S4", "S6",
			},
		},
		{
			name: "normalized_text",
			criteria: domain.EntrySearchCriteria{
				Query: "  Florida  ",
				Sort:  domain.SearchSortNewest,
			},
			want: []string{
				"S6", "S4", "S5", "S2", "S1",
			},
		},
		{
			name: "diary_only_default_sort",
			criteria: domain.EntrySearchCriteria{
				DiaryID: &fixture.travelDiary,
			},
			want: []string{
				"S4", "S3", "S2", "S1",
			},
		},
		{
			name: "diary_only_oldest",
			criteria: domain.EntrySearchCriteria{
				DiaryID: &fixture.travelDiary,
				Sort:    domain.SearchSortOldest,
			},
			want: []string{
				"S1", "S2", "S3", "S4",
			},
		},
		{
			name: "text_and_diary",
			criteria: domain.EntrySearchCriteria{
				Query:   "Florida",
				DiaryID: &fixture.travelDiary,
				Sort:    domain.SearchSortNewest,
			},
			want: []string{
				"S4", "S2", "S1",
			},
		},
		{
			name: "date_range_only",
			criteria: domain.EntrySearchCriteria{
				FromDate: &from,
				ToDate:   &to,
			},
			want: []string{
				"S3", "S5", "S2",
			},
		},
		{
			name: "from_date_only",
			criteria: domain.EntrySearchCriteria{
				FromDate: &to,
			},
			want: []string{
				"S6", "S4",
			},
		},
		{
			name: "to_date_only",
			criteria: domain.EntrySearchCriteria{
				ToDate: &from,
			},
			want: []string{"S1"},
		},
		{
			name: "text_diary_and_date_range",
			criteria: domain.EntrySearchCriteria{
				Query:    "Florida",
				DiaryID:  &fixture.travelDiary,
				FromDate: &from,
				ToDate:   &to,
				Sort:     domain.SearchSortOldest,
			},
			want: []string{"S2"},
		},
		{
			name: "inaccessible_diary",
			criteria: domain.EntrySearchCriteria{
				DiaryID: &fixture.otherDiary,
			},
			want: []string{},
		},
		{
			name: "nonexistent_diary",
			criteria: domain.EntrySearchCriteria{
				DiaryID: searchExecutionPointer(
					int64(999999999),
				),
			},
			want: []string{},
		},
		{
			name: "owner_can_find_private_entry",
			criteria: domain.EntrySearchCriteria{
				Query:   "Private Florida",
				DiaryID: &fixture.personalDiary,
			},
			want: []string{"S6"},
		},
		{
			name: "no_matching_text",
			criteria: domain.EntrySearchCriteria{
				Query: "zzzzzzzz",
			},
			want: []string{},
		},
		{
			name: "pagination_first_page",
			criteria: domain.EntrySearchCriteria{
				DiaryID: &fixture.travelDiary,
				Limit:   2,
			},
			want: []string{"S4", "S3"},
		},
		{
			name: "pagination_second_page",
			criteria: domain.EntrySearchCriteria{
				DiaryID: &fixture.travelDiary,
				Limit:   2,
				Offset:  2,
			},
			want: []string{"S2", "S1"},
		},
		{
			name: "pagination_exhausted",
			criteria: domain.EntrySearchCriteria{
				DiaryID: &fixture.travelDiary,
				Limit:   2,
				Offset:  4,
			},
			want: []string{},
		},
		{
			name: "internal_lookahead_limit",
			criteria: domain.EntrySearchCriteria{
				Query: "Florida",
				Sort:  domain.SearchSortNewest,
				Limit: domain.MaxSearchLimit + 1,
			},
			want: []string{
				"S6", "S4", "S5", "S2", "S1",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			criteria := tt.criteria

			if criteria.Limit == 0 {
				criteria.Limit =
					domain.DefaultSearchLimit
			}

			results, err := repo.Search(
				ctx,
				fixture.actorID,
				criteria,
			)

			if err != nil {
				t.Fatalf("search failed: %v", err)
			}

			wantIDs := make(
				[]int64,
				0,
				len(tt.want),
			)

			for _, ref := range tt.want {
				id, exists := fixture.entries[ref]

				if !exists {
					t.Fatalf(
						"unknown fixture reference %q",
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

			for _, result := range results {
				if result.OwnerID != fixture.actorID {
					t.Errorf(
						"unexpected owner ID: %d",
						result.OwnerID,
					)
				}

				if result.EffectivePermission !=
					authorization.PermissionOwner {

					t.Errorf(
						"expected OWNER permission, got %v",
						result.EffectivePermission,
					)
				}

				if result.OccurredAt.Location() !=
					time.UTC {

					t.Error("expected UTC timestamp")
				}

				if result.OccurredAt.Nanosecond() !=
					123456000 {

					t.Error(
						"microsecond precision was lost",
					)
				}

				if result.KeyValues["source"] !=
					"execution-test" {

					t.Errorf(
						"unexpected metadata: %v",
						result.KeyValues,
					)
				}
			}
		})
	}
}

func TestEntrySearchExecutionCompatibilityIntegration(
	t *testing.T,
) {
	db := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	fixture := createSearchExecutionFixture(
		t, ctx, db,
	)

	repo := repository.NewEntrySearchRepository(db)

	tests := []struct {
		name   string
		query  string
		limit  int32
		offset int32
	}{
		{
			name:  "full_word",
			query: "Florida",
			limit: 20,
		},
		{
			name:  "prefix",
			query: "Florid",
			limit: 20,
		},
		{
			name:  "internal_substring",
			query: "lorid",
			limit: 20,
		},
		{
			name:  "multiple_terms",
			query: "Florida vacation",
			limit: 20,
		},
		{
			name:  "no_matches",
			query: "zzzzzzzz",
			limit: 20,
		},
		{
			name:   "pagination",
			query:  "Florida",
			limit:  2,
			offset: 1,
		},
		{
			name:  "internal_lookahead",
			query: "Florida",
			limit: 101,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			criteria := domain.EntrySearchCriteria{
				Query:  tt.query,
				Sort:   domain.SearchSortRelevance,
				Limit:  tt.limit,
				Offset: tt.offset,
			}

			legacyResults, err := repo.SearchText(
				ctx,
				fixture.actorID,
				criteria,
			)

			if err != nil {
				t.Fatalf(
					"SearchText failed: %v",
					err,
				)
			}

			newResults, err := repo.Search(
				ctx,
				fixture.actorID,
				criteria,
			)

			if err != nil {
				t.Fatalf(
					"Search failed: %v",
					err,
				)
			}

			if legacyResults == nil ||
				newResults == nil {

				t.Fatal(
					"successful searches must return non-nil slices",
				)
			}

			if !reflect.DeepEqual(
				legacyResults,
				newResults,
			) {
				t.Errorf(
					"Search and SearchText returned different results",
				)

				t.Logf(
					"SearchText IDs: %v",
					searchExecutionResultIDs(
						legacyResults,
					),
				)

				t.Logf(
					"Search IDs: %v",
					searchExecutionResultIDs(
						newResults,
					),
				)
			}
		})
	}
}

func searchExecutionResultIDs(
	results []*domain.EntrySearchResult,
) []int64 {
	ids := make([]int64, 0, len(results))

	for _, result := range results {
		if result != nil {
			ids = append(ids, result.ID)
		}
	}

	return ids
}

func TestEntrySearchExecutionMappingIntegration(
	t *testing.T,
) {
	db := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	fixture := createSearchExecutionFixture(
		t, ctx, db,
	)

	repo := repository.NewEntrySearchRepository(db)

	results, err := repo.Search(
		ctx,
		fixture.actorID,
		domain.EntrySearchCriteria{
			Query:   "Florida vacation",
			DiaryID: &fixture.travelDiary,
			Limit:   20,
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(results) != 1 || results[0] == nil {
		t.Fatalf(
			"expected one mapped result, got %d",
			len(results),
		)
	}

	want := &domain.EntrySearchResult{
		ID:          fixture.entries["S1"],
		DiaryID:     fixture.travelDiary,
		DiaryName:   "Travel Journal",
		OwnerID:     fixture.actorID,
		Title:       "Florida vacation",
		Description: "We visited Miami.",
		OccurredAt:  fixture.base,
		IsPrivate:   false,
		Version:     1,
		KeyValues: map[string]string{
			"source": "execution-test",
		},
		EffectivePermission: authorization.PermissionOwner,
	}

	if !reflect.DeepEqual(results[0], want) {
		t.Errorf(
			"expected %+v, got %+v",
			want,
			results[0],
		)
	}
}

func TestEntrySearchExecutionErrorsIntegration(
	t *testing.T,
) {
	db := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	fixture := createSearchExecutionFixture(
		t, ctx, db,
	)

	repo := repository.NewEntrySearchRepository(db)

	criteria := domain.EntrySearchCriteria{
		DiaryID: &fixture.travelDiary,
		Limit:   20,
	}

	t.Run("already_cancelled_context", func(t *testing.T) {
		cancelledCtx, cancelSearch :=
			context.WithCancel(ctx)

		cancelSearch()

		results, err := repo.Search(
			cancelledCtx,
			fixture.actorID,
			criteria,
		)

		if !errors.Is(err, context.Canceled) {
			t.Errorf(
				"expected context.Canceled, got %v",
				err,
			)
		}

		if results != nil {
			t.Error("expected nil results")
		}
	})

	t.Run("expired_deadline", func(t *testing.T) {
		expiredCtx, cancelSearch :=
			context.WithDeadline(
				ctx,
				time.Now().Add(-time.Second),
			)

		defer cancelSearch()

		results, err := repo.Search(
			expiredCtx,
			fixture.actorID,
			criteria,
		)

		if !errors.Is(
			err,
			context.DeadlineExceeded,
		) {
			t.Errorf(
				"expected DeadlineExceeded, got %v",
				err,
			)
		}

		if results != nil {
			t.Error("expected nil results")
		}
	})

	t.Run("recovery_after_context_errors", func(t *testing.T) {
		results, err := repo.Search(
			ctx,
			fixture.actorID,
			criteria,
		)

		if err != nil {
			t.Fatal(err)
		}

		assertOrderedSearchResults(
			t,
			results,
			[]int64{
				fixture.entries["S4"],
				fixture.entries["S3"],
				fixture.entries["S2"],
				fixture.entries["S1"],
			},
		)
	})

	t.Run("mapping_failure_discards_partial_results", func(t *testing.T) {
		_, err := db.ExecContext(
			ctx,
			`UPDATE diary_entries
			 SET key_values = ?
			 WHERE id = ?`,
			`{"invalid":false}`,
			fixture.entries["S2"],
		)

		if err != nil {
			t.Fatal(err)
		}

		results, err := repo.Search(
			ctx,
			fixture.actorID,
			criteria,
		)

		if err == nil {
			t.Error("expected metadata mapping error")
		}

		if results != nil {
			t.Error(
				"expected partial results to be discarded",
			)
		}
	})

	t.Run("recovery_after_mapping_failure", func(t *testing.T) {
		_, err := db.ExecContext(
			ctx,
			`UPDATE diary_entries
			 SET key_values = ?
			 WHERE id = ?`,
			`{"source":"execution-test"}`,
			fixture.entries["S2"],
		)

		if err != nil {
			t.Fatal(err)
		}

		results, err := repo.Search(
			ctx,
			fixture.actorID,
			criteria,
		)

		if err != nil {
			t.Fatal(err)
		}

		assertOrderedSearchResults(
			t,
			results,
			[]int64{
				fixture.entries["S4"],
				fixture.entries["S3"],
				fixture.entries["S2"],
				fixture.entries["S1"],
			},
		)
	})

	// Keep this subtest last because it closes
	// the database handle used by this test.
	t.Run("closed_database", func(t *testing.T) {
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}

		results, err := repo.Search(
			ctx,
			fixture.actorID,
			criteria,
		)

		if err == nil {
			t.Error("expected database execution error")
		}

		if results != nil {
			t.Error("expected nil results")
		}
	})
}

func TestEntrySearchExecutionResourcesIntegration(
	t *testing.T,
) {
	db := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	fixture := createSearchExecutionFixture(
		t, ctx, db,
	)

	repo := repository.NewEntrySearchRepository(db)

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	tests := []struct {
		name     string
		criteria domain.EntrySearchCriteria
		want     []int64
	}{
		{
			name: "repeated_successful_searches",
			criteria: domain.EntrySearchCriteria{
				DiaryID: &fixture.travelDiary,
				Limit:   20,
			},
			want: []int64{
				fixture.entries["S4"],
				fixture.entries["S3"],
				fixture.entries["S2"],
				fixture.entries["S1"],
			},
		},
		{
			name: "repeated_empty_searches",
			criteria: domain.EntrySearchCriteria{
				Query: "zzzzzzzz",
				Limit: 20,
			},
			want: []int64{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for i := 0; i < 25; i++ {
				searchCtx, cancelSearch :=
					context.WithTimeout(
						ctx,
						3*time.Second,
					)

				results, err := repo.Search(
					searchCtx,
					fixture.actorID,
					tt.criteria,
				)

				// Inspect connection usage before
				// cancelling the search context.
				inUse := db.Stats().InUse

				cancelSearch()

				if err != nil {
					t.Fatalf(
						"iteration %d failed: %v",
						i,
						err,
					)
				}

				assertOrderedSearchResults(
					t,
					results,
					tt.want,
				)

				if inUse != 0 {
					t.Fatalf(
						"iteration %d: expected zero connections in use, got %d",
						i,
						inUse,
					)
				}
			}
		})
	}

	t.Run("mapping_failure_releases_connection", func(t *testing.T) {
		_, err := db.ExecContext(
			ctx,
			`UPDATE diary_entries
			 SET key_values = ?
			 WHERE id = ?`,
			`{"invalid":true}`,
			fixture.entries["S4"],
		)

		if err != nil {
			t.Fatal(err)
		}

		searchCtx, cancelSearch :=
			context.WithTimeout(
				ctx,
				3*time.Second,
			)

		results, err := repo.Search(
			searchCtx,
			fixture.actorID,
			domain.EntrySearchCriteria{
				DiaryID: &fixture.travelDiary,
				Limit:   20,
			},
		)

		inUse := db.Stats().InUse

		cancelSearch()

		if err == nil {
			t.Error("expected mapping error")
		}

		if results != nil {
			t.Error("expected nil results")
		}

		if inUse != 0 {
			t.Errorf(
				"expected zero connections in use, got %d",
				inUse,
			)
		}

		// A subsequent database operation must
		// still be able to acquire the connection.
		repairCtx, cancelRepair :=
			context.WithTimeout(
				ctx,
				3*time.Second,
			)

		defer cancelRepair()

		_, err = db.ExecContext(
			repairCtx,
			`UPDATE diary_entries
			 SET key_values = ?
			 WHERE id = ?`,
			`{"source":"execution-test"}`,
			fixture.entries["S4"],
		)

		if err != nil {
			t.Fatalf(
				"connection unavailable after failure: %v",
				err,
			)
		}
	})
}
