//go:build integration

package integration

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/repository"
	"diary-api/tests/testutil"
)

func TestEntrySearchContextIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	ownerID, entryID := createSearchErrorFixture(
		t, ctx, db,
	)

	repo := repository.NewEntrySearchRepository(db)

	criteria := newSearchErrorCriteria("Cypress")

	t.Run("already_cancelled_context", func(t *testing.T) {
		cancelledCtx, cancelRequest := context.WithCancel(ctx)
		cancelRequest()

		results, err := repo.SearchText(
			cancelledCtx,
			ownerID,
			criteria,
		)

		assertSearchFailure(
			t,
			results,
			err,
			context.Canceled,
		)
	})

	t.Run("already_expired_deadline", func(t *testing.T) {
		expiredCtx, cancelRequest := context.WithDeadline(
			ctx,
			time.Now().Add(-time.Second),
		)
		defer cancelRequest()

		results, err := repo.SearchText(
			expiredCtx,
			ownerID,
			criteria,
		)

		assertSearchFailure(
			t,
			results,
			err,
			context.DeadlineExceeded,
		)
	})

	t.Run("recovery_after_context_errors", func(t *testing.T) {
		results, err := repo.SearchText(
			ctx,
			ownerID,
			criteria,
		)

		if err != nil {
			t.Fatalf(
				"search failed after context errors: %v",
				err,
			)
		}

		assertOrderedSearchResults(
			t,
			results,
			[]int64{entryID},
		)
	})
}

func TestEntrySearchConnectionWaitIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	ownerID, entryID := createSearchErrorFixture(
		t, ctx, db,
	)

	repo := repository.NewEntrySearchRepository(db)

	criteria := newSearchErrorCriteria("Cypress")

	// Restrict the connection pool to one connection.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	t.Run("cancel_while_waiting_for_connection", func(t *testing.T) {
		conn, err := db.Conn(ctx)
		if err != nil {
			t.Fatalf(
				"reserve database connection: %v",
				err,
			)
		}
		defer conn.Close()

		requestCtx, cancelRequest := context.WithCancel(ctx)
		defer cancelRequest()

		type outcome struct {
			results []*domain.EntrySearchResult
			err     error
		}

		completed := make(chan outcome, 1)

		initialWaitCount := db.Stats().WaitCount

		go func() {
			results, err := repo.SearchText(
				requestCtx,
				ownerID,
				criteria,
			)

			completed <- outcome{
				results: results,
				err:     err,
			}
		}()

		waitForSearchConnectionWait(
			t,
			db,
			initialWaitCount,
		)

		cancelRequest()

		select {
		case result := <-completed:
			assertSearchFailure(
				t,
				result.results,
				result.err,
				context.Canceled,
			)

		case <-time.After(5 * time.Second):
			t.Fatal(
				"search did not terminate after cancellation",
			)
		}
	})

	t.Run("deadline_while_waiting_for_connection", func(t *testing.T) {
		conn, err := db.Conn(ctx)
		if err != nil {
			t.Fatalf(
				"reserve database connection: %v",
				err,
			)
		}
		defer conn.Close()

		requestCtx, cancelRequest := context.WithTimeout(
			ctx,
			250*time.Millisecond,
		)
		defer cancelRequest()

		initialWaitCount := db.Stats().WaitCount

		results, err := repo.SearchText(
			requestCtx,
			ownerID,
			criteria,
		)

		assertSearchFailure(
			t,
			results,
			err,
			context.DeadlineExceeded,
		)

		if db.Stats().WaitCount <= initialWaitCount {
			t.Error(
				"expected search to wait for a database connection",
			)
		}
	})

	t.Run("recovery_after_connection_wait_errors", func(t *testing.T) {
		recoveryCtx, cancelRequest := context.WithTimeout(
			ctx,
			5*time.Second,
		)
		defer cancelRequest()

		results, err := repo.SearchText(
			recoveryCtx,
			ownerID,
			criteria,
		)

		if err != nil {
			t.Fatalf(
				"search failed after connection wait errors: %v",
				err,
			)
		}

		assertOrderedSearchResults(
			t,
			results,
			[]int64{entryID},
		)
	})
}

func TestEntrySearchClosedDatabaseIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	ownerID, entryID := createSearchErrorFixture(
		t, ctx, db,
	)

	repo := repository.NewEntrySearchRepository(db)

	criteria := newSearchErrorCriteria("Cypress")

	// Establish that the repository works before closing
	// the database.
	results, err := repo.SearchText(
		ctx,
		ownerID,
		criteria,
	)

	if err != nil {
		t.Fatalf("initial search failed: %v", err)
	}

	assertOrderedSearchResults(
		t,
		results,
		[]int64{entryID},
	)

	if err := db.Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}

	results, err = repo.SearchText(
		ctx,
		ownerID,
		criteria,
	)

	assertSearchFailure(
		t,
		results,
		err,
		nil,
	)
}

func createSearchErrorFixture(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
) (int64, int64) {
	t.Helper()

	ownerID := insertSearchTestUser(
		t, ctx, db, "searcherrorowner",
	)

	diaryID := insertSearchTestDiary(
		t, ctx, db,
		ownerID, "Error Handling Journal", true,
	)

	entryID := insertSearchTestEntry(
		t,
		ctx,
		db,
		diaryID,
		ownerID,
		"Cypress journal entry",
		"Search error handling fixture",
		time.Date(
			2026, time.July, 1,
			12, 0, 0, 0, time.UTC,
		),
		false,
		`{"source":"error-test"}`,
	)

	return ownerID, entryID
}

func newSearchErrorCriteria(
	query string,
) domain.EntrySearchCriteria {
	return domain.EntrySearchCriteria{
		Query:  query,
		Limit:  domain.DefaultSearchLimit,
		Offset: 0,
	}.Normalize()
}

func assertSearchFailure(
	t *testing.T,
	results []*domain.EntrySearchResult,
	err error,
	wantErr error,
) {
	t.Helper()

	if err == nil {
		t.Fatal("expected search error, got nil")
	}

	if wantErr != nil && !errors.Is(err, wantErr) {
		t.Errorf(
			"expected error %v, got %v",
			wantErr,
			err,
		)
	}

	if results != nil {
		t.Errorf(
			"expected nil results on failure, got %d records",
			len(results),
		)
	}
}

func waitForSearchConnectionWait(
	t *testing.T,
	db *sql.DB,
	initialWaitCount int64,
) {
	t.Helper()

	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()

	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()

	for {
		if db.Stats().WaitCount > initialWaitCount {
			return
		}

		select {
		case <-ticker.C:

		case <-timer.C:
			t.Fatal(
				"search did not enter the connection wait queue",
			)
		}
	}
}

func TestEntrySearchInvalidMetadataIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	ownerID := insertSearchTestUser(
		t, ctx, db, "searchinvalidmetadataowner",
	)

	diaryID := insertSearchTestDiary(
		t, ctx, db,
		ownerID, "Invalid Metadata Journal", true,
	)

	repo := repository.NewEntrySearchRepository(db)

	baseTime := time.Date(
		2026, time.July, 1,
		12, 0, 0, 0, time.UTC,
	)

	tests := []struct {
		name     string
		metadata string
	}{
		{
			"numeric_value",
			`{"temperature":25}`,
		},
		{
			"decimal_value",
			`{"temperature":25.75}`,
		},
		{
			"boolean_value",
			`{"completed":true}`,
		},
		{
			"null_value",
			`{"notes":null}`,
		},
		{
			"nested_object",
			`{"location":{"city":"Arusha"}}`,
		},
		{
			"array_value",
			`{"tags":["travel","holiday"]}`,
		},
		{
			"mixed_valid_and_invalid_values",
			`{"city":"Arusha","temperature":25}`,
		},
	}

	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			query := fmt.Sprintf(
				"invalidmetadatacase%03d",
				i,
			)

			criteria := newSearchErrorCriteria(query)

			entryID := insertSearchTestEntry(
				t,
				ctx,
				db,
				diaryID,
				ownerID,
				query,
				"Invalid metadata fixture",
				baseTime,
				false,
				tt.metadata,
			)

			results, err := repo.SearchText(
				ctx,
				ownerID,
				criteria,
			)

			assertSearchFailure(
				t,
				results,
				err,
				nil,
			)

			// Repair the stored metadata and verify that
			// subsequent searches recover.
			executeSearchAuthorizationSQL(
				t, ctx, db,
				`UPDATE diary_entries
				 SET key_values = ?
				 WHERE id = ?`,
				`{"status":"repaired"}`,
				entryID,
			)

			results, err = repo.SearchText(
				ctx,
				ownerID,
				criteria,
			)

			if err != nil {
				t.Fatalf(
					"search failed after metadata repair: %v",
					err,
				)
			}

			assertOrderedSearchResults(
				t,
				results,
				[]int64{entryID},
			)

			if results[0].KeyValues["status"] != "repaired" {
				t.Errorf(
					"unexpected repaired metadata: %#v",
					results[0].KeyValues,
				)
			}
		})
	}
}

func TestEntrySearchPartialResultFailureIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	ownerID := insertSearchTestUser(
		t, ctx, db, "searchpartialfailureowner",
	)

	diaryID := insertSearchTestDiary(
		t, ctx, db,
		ownerID, "Partial Failure Journal", true,
	)

	repo := repository.NewEntrySearchRepository(db)

	baseTime := time.Date(
		2026, time.July, 1,
		12, 0, 0, 0, time.UTC,
	)

	insert := func(
		occurredAt time.Time,
		metadata string,
	) int64 {
		t.Helper()

		return insertSearchTestEntry(
			t,
			ctx,
			db,
			diaryID,
			ownerID,
			"Hemlock",
			"Identical search content",
			occurredAt,
			false,
			metadata,
		)
	}

	firstID := insert(
		baseTime.Add(3*time.Hour),
		`{"status":"valid"}`,
	)

	secondID := insert(
		baseTime.Add(2*time.Hour),
		`{"status":"valid"}`,
	)

	invalidID := insert(
		baseTime.Add(time.Hour),
		`{"status":false}`,
	)

	lastID := insert(
		baseTime,
		`{"status":"valid"}`,
	)

	criteria := newSearchErrorCriteria("Hemlock")

	t.Run("valid_prefix_of_result_set", func(t *testing.T) {
		firstPage := criteria
		firstPage.Limit = 2

		results, err := repo.SearchText(
			ctx,
			ownerID,
			firstPage,
		)

		if err != nil {
			t.Fatalf("valid prefix search failed: %v", err)
		}

		assertOrderedSearchResults(
			t,
			results,
			[]int64{firstID, secondID},
		)
	})

	t.Run("failure_discards_partial_results", func(t *testing.T) {
		results, err := repo.SearchText(
			ctx,
			ownerID,
			criteria,
		)

		assertSearchFailure(
			t,
			results,
			err,
			nil,
		)
	})

	t.Run("recovery_after_mapping_failure", func(t *testing.T) {
		executeSearchAuthorizationSQL(
			t, ctx, db,
			`UPDATE diary_entries
			 SET key_values = ?
			 WHERE id = ?`,
			`{"status":"repaired"}`,
			invalidID,
		)

		results, err := repo.SearchText(
			ctx,
			ownerID,
			criteria,
		)

		if err != nil {
			t.Fatalf(
				"search failed after mapping recovery: %v",
				err,
			)
		}

		assertOrderedSearchResults(
			t,
			results,
			[]int64{
				firstID,
				secondID,
				invalidID,
				lastID,
			},
		)
	})
}

func TestEntrySearchResourceManagementIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	ownerID, entryID := createSearchErrorFixture(
		t, ctx, db,
	)

	repo := repository.NewEntrySearchRepository(db)

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	criteria := newSearchErrorCriteria("Cypress")

	t.Run("repeated_successful_searches", func(t *testing.T) {
		for i := 0; i < 50; i++ {
			requestCtx, cancelRequest := context.WithTimeout(
				ctx,
				3*time.Second,
			)

			results, err := repo.SearchText(
				requestCtx,
				ownerID,
				criteria,
			)

			cancelRequest()

			if err != nil {
				t.Fatalf(
					"search iteration %d failed: %v",
					i,
					err,
				)
			}

			if len(results) != 1 ||
				results[0] == nil ||
				results[0].ID != entryID {
				t.Fatalf(
					"unexpected results at iteration %d",
					i,
				)
			}

			if inUse := db.Stats().InUse; inUse != 0 {
				t.Fatalf(
					"iteration %d: expected zero in-use connections, got %d",
					i,
					inUse,
				)
			}
		}
	})

	t.Run("repeated_empty_searches", func(t *testing.T) {
		emptyCriteria := newSearchErrorCriteria(
			"zzzzzzzz",
		)

		for i := 0; i < 20; i++ {
			requestCtx, cancelRequest := context.WithTimeout(
				ctx,
				3*time.Second,
			)

			results, err := repo.SearchText(
				requestCtx,
				ownerID,
				emptyCriteria,
			)

			cancelRequest()

			if err != nil {
				t.Fatalf(
					"empty search iteration %d failed: %v",
					i,
					err,
				)
			}

			if results == nil || len(results) != 0 {
				t.Fatalf(
					"expected non-nil empty result slice at iteration %d",
					i,
				)
			}

			if inUse := db.Stats().InUse; inUse != 0 {
				t.Fatalf(
					"iteration %d: expected zero in-use connections, got %d",
					i,
					inUse,
				)
			}
		}
	})

	t.Run("mapping_failure_releases_connection", func(t *testing.T) {
		executeSearchAuthorizationSQL(
			t, ctx, db,
			`UPDATE diary_entries
			 SET key_values = ?
			 WHERE id = ?`,
			`{"status":false}`,
			entryID,
		)

		requestCtx, cancelRequest := context.WithTimeout(
			ctx,
			3*time.Second,
		)

		results, err := repo.SearchText(
			requestCtx,
			ownerID,
			criteria,
		)

		// Check the pool before cancelling the context.
		// Cancellation should not conceal a leaked Rows.
		inUse := db.Stats().InUse

		cancelRequest()

		assertSearchFailure(
			t,
			results,
			err,
			nil,
		)

		if inUse != 0 {
			t.Errorf(
				"expected zero in-use connections after mapping failure, got %d",
				inUse,
			)
		}
	})

	t.Run("connection_available_after_failure", func(t *testing.T) {
		recoveryCtx, cancelRequest := context.WithTimeout(
			ctx,
			5*time.Second,
		)
		defer cancelRequest()

		executeSearchAuthorizationSQL(
			t, recoveryCtx, db,
			`UPDATE diary_entries
			 SET key_values = ?
			 WHERE id = ?`,
			`{"status":"recovered"}`,
			entryID,
		)

		results, err := repo.SearchText(
			recoveryCtx,
			ownerID,
			criteria,
		)

		if err != nil {
			t.Fatalf(
				"search failed after resource recovery: %v",
				err,
			)
		}

		assertOrderedSearchResults(
			t,
			results,
			[]int64{entryID},
		)

		if inUse := db.Stats().InUse; inUse != 0 {
			t.Errorf(
				"expected zero in-use connections, got %d",
				inUse,
			)
		}
	})
}
