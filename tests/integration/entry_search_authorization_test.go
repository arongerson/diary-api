//go:build integration

package integration

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"diary-api/internal/modules/diary/authorization"
	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/repository"
	"diary-api/tests/testutil"
)

type searchAuthorizationFixture struct {
	ownerID       int64
	writerID      int64
	readerID      int64
	strangerID    int64
	sharedDiary   int64
	privateDiary  int64
	strangerDiary int64
	entries       map[string]int64
}

type searchAuthorizationExpectation struct {
	entryID    int64
	permission authorization.Permission
}

func TestEntrySearchAuthorizationIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	f := createSearchAuthorizationFixture(t, ctx, db)

	repo := repository.NewEntrySearchRepository(db)

	t.Run("baseline_authorization", func(t *testing.T) {
		tests := []struct {
			name   string
			userID int64
			want   map[int64]authorization.Permission
		}{
			{
				name:   "owner",
				userID: f.ownerID,
				want: map[int64]authorization.Permission{
					f.entries["E1"]: authorization.PermissionOwner,
					f.entries["E2"]: authorization.PermissionOwner,
					f.entries["E3"]: authorization.PermissionOwner,
					f.entries["E6"]: authorization.PermissionOwner,
					f.entries["E7"]: authorization.PermissionOwner,
				},
			},
			{
				name:   "writer",
				userID: f.writerID,
				want: map[int64]authorization.Permission{
					f.entries["E1"]: authorization.PermissionReadWrite,
					f.entries["E3"]: authorization.PermissionReadWrite,
					f.entries["E4"]: authorization.PermissionReadWrite,
				},
			},
			{
				name:   "reader",
				userID: f.readerID,
				want: map[int64]authorization.Permission{
					f.entries["E1"]: authorization.PermissionRead,
					f.entries["E3"]: authorization.PermissionRead,
				},
			},
			{
				name:   "stranger",
				userID: f.strangerID,
				want: map[int64]authorization.Permission{
					f.entries["E8"]: authorization.PermissionOwner,
					f.entries["E9"]: authorization.PermissionOwner,
				},
			},
		}

		queries := []string{
			"Evergreen",
			"Ever",
			"green",
			"EVERGREEN",
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				for _, query := range queries {
					t.Run(query, func(t *testing.T) {
						results := executeAuthorizationSearch(
							t, ctx, repo, tt.userID,
							query, 100, 0,
						)

						assertSearchAuthorizationResults(
							t, results, tt.want,
						)
					})
				}
			})
		}
	})

	t.Run("permission_downgrade", func(t *testing.T) {
		executeSearchAuthorizationSQL(
			t, ctx, db,
			`UPDATE diary_access
			 SET permission = 'READ'
			 WHERE diary_id = ? AND user_id = ?`,
			f.sharedDiary, f.writerID,
		)

		results := executeAuthorizationSearch(
			t, ctx, repo, f.writerID,
			"Evergreen", 100, 0,
		)

		assertSearchAuthorizationResults(
			t, results,
			map[int64]authorization.Permission{
				f.entries["E1"]: authorization.PermissionRead,
				f.entries["E3"]: authorization.PermissionRead,
				f.entries["E4"]: authorization.PermissionRead,
			},
		)
	})

	t.Run("permission_upgrade", func(t *testing.T) {
		executeSearchAuthorizationSQL(
			t, ctx, db,
			`UPDATE diary_access
			 SET permission = 'READ_WRITE'
			 WHERE diary_id = ? AND user_id = ?`,
			f.sharedDiary, f.writerID,
		)

		results := executeAuthorizationSearch(
			t, ctx, repo, f.writerID,
			"Evergreen", 100, 0,
		)

		assertSearchAuthorizationResults(
			t, results,
			map[int64]authorization.Permission{
				f.entries["E1"]: authorization.PermissionReadWrite,
				f.entries["E3"]: authorization.PermissionReadWrite,
				f.entries["E4"]: authorization.PermissionReadWrite,
			},
		)
	})

	t.Run("entry_privacy_enabled", func(t *testing.T) {
		executeSearchAuthorizationSQL(
			t, ctx, db,
			`UPDATE diary_entries
			 SET is_private = TRUE
			 WHERE id = ?`,
			f.entries["E3"],
		)

		t.Run("owner_cannot_discover_writer_private_entry", func(t *testing.T) {
			results := executeAuthorizationSearch(
				t, ctx, repo, f.ownerID,
				"Evergreen", 100, 0,
			)

			assertSearchAuthorizationResults(
				t, results,
				map[int64]authorization.Permission{
					f.entries["E1"]: authorization.PermissionOwner,
					f.entries["E2"]: authorization.PermissionOwner,
					f.entries["E6"]: authorization.PermissionOwner,
					f.entries["E7"]: authorization.PermissionOwner,
				},
			)
		})

		t.Run("reader_loses_entry_access", func(t *testing.T) {
			results := executeAuthorizationSearch(
				t, ctx, repo, f.readerID,
				"Evergreen", 100, 0,
			)

			assertSearchAuthorizationResults(
				t, results,
				map[int64]authorization.Permission{
					f.entries["E1"]: authorization.PermissionRead,
				},
			)
		})

		t.Run("creator_retains_entry_access", func(t *testing.T) {
			results := executeAuthorizationSearch(
				t, ctx, repo, f.writerID,
				"Evergreen", 100, 0,
			)

			assertSearchAuthorizationResults(
				t, results,
				map[int64]authorization.Permission{
					f.entries["E1"]: authorization.PermissionReadWrite,
					f.entries["E3"]: authorization.PermissionReadWrite,
					f.entries["E4"]: authorization.PermissionReadWrite,
				},
			)
		})
	})

	t.Run("entry_privacy_disabled", func(t *testing.T) {
		executeSearchAuthorizationSQL(
			t, ctx, db,
			`UPDATE diary_entries
			 SET is_private = FALSE
			 WHERE id = ?`,
			f.entries["E3"],
		)

		results := executeAuthorizationSearch(
			t, ctx, repo, f.readerID,
			"Evergreen", 100, 0,
		)

		assertSearchAuthorizationResults(
			t, results,
			map[int64]authorization.Permission{
				f.entries["E1"]: authorization.PermissionRead,
				f.entries["E3"]: authorization.PermissionRead,
			},
		)
	})

	t.Run("diary_privacy_enabled", func(t *testing.T) {
		executeSearchAuthorizationSQL(
			t, ctx, db,
			`UPDATE diaries
			 SET is_private = TRUE
			 WHERE id = ?`,
			f.sharedDiary,
		)

		t.Run("writer_loses_all_access", func(t *testing.T) {
			results := executeAuthorizationSearch(
				t, ctx, repo, f.writerID,
				"Evergreen", 100, 0,
			)

			assertSearchAuthorizationResults(
				t, results, nil,
			)
		})

		t.Run("reader_loses_all_access", func(t *testing.T) {
			results := executeAuthorizationSearch(
				t, ctx, repo, f.readerID,
				"Evergreen", 100, 0,
			)

			assertSearchAuthorizationResults(
				t, results, nil,
			)
		})

		t.Run("owner_retains_access", func(t *testing.T) {
			results := executeAuthorizationSearch(
				t, ctx, repo, f.ownerID,
				"Evergreen", 100, 0,
			)

			assertSearchAuthorizationResults(
				t, results,
				map[int64]authorization.Permission{
					f.entries["E1"]: authorization.PermissionOwner,
					f.entries["E2"]: authorization.PermissionOwner,
					f.entries["E3"]: authorization.PermissionOwner,
					f.entries["E6"]: authorization.PermissionOwner,
					f.entries["E7"]: authorization.PermissionOwner,
				},
			)
		})
	})

	t.Run("diary_privacy_disabled", func(t *testing.T) {
		executeSearchAuthorizationSQL(
			t, ctx, db,
			`UPDATE diaries
			 SET is_private = FALSE
			 WHERE id = ?`,
			f.sharedDiary,
		)

		t.Run("writer_grant_reactivated", func(t *testing.T) {
			results := executeAuthorizationSearch(
				t, ctx, repo, f.writerID,
				"Evergreen", 100, 0,
			)

			assertSearchAuthorizationResults(
				t, results,
				map[int64]authorization.Permission{
					f.entries["E1"]: authorization.PermissionReadWrite,
					f.entries["E3"]: authorization.PermissionReadWrite,
					f.entries["E4"]: authorization.PermissionReadWrite,
				},
			)
		})

		t.Run("reader_grant_reactivated", func(t *testing.T) {
			results := executeAuthorizationSearch(
				t, ctx, repo, f.readerID,
				"Evergreen", 100, 0,
			)

			assertSearchAuthorizationResults(
				t, results,
				map[int64]authorization.Permission{
					f.entries["E1"]: authorization.PermissionRead,
					f.entries["E3"]: authorization.PermissionRead,
				},
			)
		})
	})

	t.Run("access_revocation", func(t *testing.T) {
		executeSearchAuthorizationSQL(
			t, ctx, db,
			`DELETE FROM diary_access
			 WHERE diary_id = ? AND user_id = ?`,
			f.sharedDiary, f.writerID,
		)

		t.Run("revoked_writer_cannot_search_own_entries", func(t *testing.T) {
			results := executeAuthorizationSearch(
				t, ctx, repo, f.writerID,
				"Evergreen", 100, 0,
			)

			assertSearchAuthorizationResults(
				t, results, nil,
			)
		})

		t.Run("reader_access_unaffected", func(t *testing.T) {
			results := executeAuthorizationSearch(
				t, ctx, repo, f.readerID,
				"Evergreen", 100, 0,
			)

			assertSearchAuthorizationResults(
				t, results,
				map[int64]authorization.Permission{
					f.entries["E1"]: authorization.PermissionRead,
					f.entries["E3"]: authorization.PermissionRead,
				},
			)
		})
	})

	t.Run("access_regrant", func(t *testing.T) {
		insertSearchAuthorizationGrant(
			t, ctx, db,
			f.sharedDiary,
			f.writerID,
			f.ownerID,
			"READ_WRITE",
		)

		results := executeAuthorizationSearch(
			t, ctx, repo, f.writerID,
			"Evergreen", 100, 0,
		)

		assertSearchAuthorizationResults(
			t, results,
			map[int64]authorization.Permission{
				f.entries["E1"]: authorization.PermissionReadWrite,
				f.entries["E3"]: authorization.PermissionReadWrite,
				f.entries["E4"]: authorization.PermissionReadWrite,
			},
		)
	})

	t.Run("entry_soft_deletion", func(t *testing.T) {
		executeSearchAuthorizationSQL(
			t, ctx, db,
			`UPDATE diary_entries
			 SET deleted_at = CURRENT_TIMESTAMP(6)
			 WHERE id = ?`,
			f.entries["E1"],
		)

		t.Run("owner", func(t *testing.T) {
			results := executeAuthorizationSearch(
				t, ctx, repo, f.ownerID,
				"Evergreen", 100, 0,
			)

			assertSearchAuthorizationResults(
				t, results,
				map[int64]authorization.Permission{
					f.entries["E2"]: authorization.PermissionOwner,
					f.entries["E3"]: authorization.PermissionOwner,
					f.entries["E6"]: authorization.PermissionOwner,
					f.entries["E7"]: authorization.PermissionOwner,
				},
			)
		})

		t.Run("writer", func(t *testing.T) {
			results := executeAuthorizationSearch(
				t, ctx, repo, f.writerID,
				"Evergreen", 100, 0,
			)

			assertSearchAuthorizationResults(
				t, results,
				map[int64]authorization.Permission{
					f.entries["E3"]: authorization.PermissionReadWrite,
					f.entries["E4"]: authorization.PermissionReadWrite,
				},
			)
		})

		t.Run("reader", func(t *testing.T) {
			results := executeAuthorizationSearch(
				t, ctx, repo, f.readerID,
				"Evergreen", 100, 0,
			)

			assertSearchAuthorizationResults(
				t, results,
				map[int64]authorization.Permission{
					f.entries["E3"]: authorization.PermissionRead,
				},
			)
		})
	})

	t.Run("diary_soft_deletion", func(t *testing.T) {
		executeSearchAuthorizationSQL(
			t, ctx, db,
			`UPDATE diaries
			 SET deleted_at = CURRENT_TIMESTAMP(6)
			 WHERE id = ?`,
			f.sharedDiary,
		)

		t.Run("owner", func(t *testing.T) {
			results := executeAuthorizationSearch(
				t, ctx, repo, f.ownerID,
				"Evergreen", 100, 0,
			)

			assertSearchAuthorizationResults(
				t, results,
				map[int64]authorization.Permission{
					f.entries["E6"]: authorization.PermissionOwner,
					f.entries["E7"]: authorization.PermissionOwner,
				},
			)
		})

		t.Run("writer", func(t *testing.T) {
			results := executeAuthorizationSearch(
				t, ctx, repo, f.writerID,
				"Evergreen", 100, 0,
			)

			assertSearchAuthorizationResults(
				t, results, nil,
			)
		})

		t.Run("reader", func(t *testing.T) {
			results := executeAuthorizationSearch(
				t, ctx, repo, f.readerID,
				"Evergreen", 100, 0,
			)

			assertSearchAuthorizationResults(
				t, results, nil,
			)
		})

		t.Run("unrelated_diary_unaffected", func(t *testing.T) {
			results := executeAuthorizationSearch(
				t, ctx, repo, f.strangerID,
				"Evergreen", 100, 0,
			)

			assertSearchAuthorizationResults(
				t, results,
				map[int64]authorization.Permission{
					f.entries["E8"]: authorization.PermissionOwner,
					f.entries["E9"]: authorization.PermissionOwner,
				},
			)
		})
	})
}

func createSearchAuthorizationFixture(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
) searchAuthorizationFixture {
	t.Helper()

	f := searchAuthorizationFixture{
		entries: make(map[string]int64),
	}

	f.ownerID = insertSearchTestUser(
		t, ctx, db, "authsearchowner",
	)

	f.writerID = insertSearchTestUser(
		t, ctx, db, "authsearchwriter",
	)

	f.readerID = insertSearchTestUser(
		t, ctx, db, "authsearchreader",
	)

	f.strangerID = insertSearchTestUser(
		t, ctx, db, "authsearchstranger",
	)

	f.sharedDiary = insertSearchTestDiary(
		t, ctx, db,
		f.ownerID, "Shared Journal", false,
	)

	f.privateDiary = insertSearchTestDiary(
		t, ctx, db,
		f.ownerID, "Private Journal", true,
	)

	f.strangerDiary = insertSearchTestDiary(
		t, ctx, db,
		f.strangerID, "Unrelated Journal", true,
	)

	for _, diaryID := range []int64{
		f.sharedDiary,
		f.privateDiary,
	} {
		insertSearchAuthorizationGrant(
			t, ctx, db,
			diaryID, f.writerID,
			f.ownerID, "READ_WRITE",
		)

		insertSearchAuthorizationGrant(
			t, ctx, db,
			diaryID, f.readerID,
			f.ownerID, "READ",
		)
	}

	entries := []struct {
		ref       string
		diaryID   int64
		ownerID   int64
		isPrivate bool
	}{
		{"E1", f.sharedDiary, f.ownerID, false},
		{"E2", f.sharedDiary, f.ownerID, true},
		{"E3", f.sharedDiary, f.writerID, false},
		{"E4", f.sharedDiary, f.writerID, true},
		{"E5", f.sharedDiary, f.ownerID, false},
		{"E6", f.privateDiary, f.ownerID, false},
		{"E7", f.privateDiary, f.ownerID, true},
		{"E8", f.strangerDiary, f.strangerID, false},
		{"E9", f.strangerDiary, f.strangerID, true},
	}

	baseTime := time.Date(
		2026, time.July, 1,
		12, 0, 0, 0, time.UTC,
	)

	for i, entry := range entries {
		f.entries[entry.ref] = insertSearchTestEntry(
			t,
			ctx,
			db,
			entry.diaryID,
			entry.ownerID,
			fmt.Sprintf("Evergreen entry %s", entry.ref),
			"Evergreen authorization test fixture.",
			baseTime.Add(time.Duration(i)*time.Hour),
			entry.isPrivate,
			`{"source":"authorization-test"}`,
		)
	}

	executeSearchAuthorizationSQL(
		t, ctx, db,
		`UPDATE diary_entries
		 SET deleted_at = CURRENT_TIMESTAMP(6)
		 WHERE id = ?`,
		f.entries["E5"],
	)

	return f
}

func insertSearchAuthorizationGrant(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
	diaryID int64,
	userID int64,
	grantedBy int64,
	permission string,
) {
	t.Helper()

	executeSearchAuthorizationSQL(
		t, ctx, db,
		`INSERT INTO diary_access (
			diary_id,
			user_id,
			permission,
			granted_by
		) VALUES (?, ?, ?, ?)`,
		diaryID,
		userID,
		permission,
		grantedBy,
	)
}

func executeSearchAuthorizationSQL(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
	query string,
	args ...any,
) {
	t.Helper()

	result, err := db.ExecContext(ctx, query, args...)

	if err != nil {
		t.Fatalf(
			"authorization fixture SQL failed: %v",
			err,
		)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		t.Fatalf("read affected rows: %v", err)
	}

	if affected != 1 {
		t.Fatalf(
			"expected one affected row, got %d",
			affected,
		)
	}
}

func executeAuthorizationSearch(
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

	if err := criteria.Validate(); err != nil {
		t.Fatalf("invalid search criteria: %v", err)
	}

	results, err := repo.SearchText(
		ctx, userID, criteria,
	)

	if err != nil {
		t.Fatalf("authorization search failed: %v", err)
	}

	if results == nil {
		t.Fatal("expected non-nil result slice")
	}

	return results
}

func assertSearchAuthorizationResults(
	t *testing.T,
	results []*domain.EntrySearchResult,
	want map[int64]authorization.Permission,
) {
	t.Helper()

	if len(results) != len(want) {
		t.Errorf(
			"expected %d authorized results, got %d",
			len(want), len(results),
		)
	}

	seen := make(map[int64]bool)

	for _, result := range results {
		if result == nil {
			t.Error("unexpected nil search result")
			continue
		}

		if seen[result.ID] {
			t.Errorf(
				"duplicate search result: entry %d",
				result.ID,
			)
		}

		seen[result.ID] = true

		expectedPermission, exists := want[result.ID]

		if !exists {
			t.Errorf(
				"unexpected or unauthorized entry: %d (%s)",
				result.ID,
				result.Title,
			)

			continue
		}

		if result.EffectivePermission != expectedPermission {
			t.Errorf(
				"entry %d: expected permission %s, got %s",
				result.ID,
				expectedPermission,
				result.EffectivePermission,
			)
		}
	}

	for entryID := range want {
		if !seen[entryID] {
			t.Errorf(
				"expected authorized entry %d is missing",
				entryID,
			)
		}
	}
}

func TestEntrySearchAuthorizationBeforePagination(
	t *testing.T,
) {
	db := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	f := createSearchAuthorizationFixture(t, ctx, db)

	repo := repository.NewEntrySearchRepository(db)

	tests := []struct {
		name   string
		userID int64
		want   map[int64]authorization.Permission
	}{
		{
			name:   "owner",
			userID: f.ownerID,
			want: map[int64]authorization.Permission{
				f.entries["E1"]: authorization.PermissionOwner,
				f.entries["E2"]: authorization.PermissionOwner,
				f.entries["E3"]: authorization.PermissionOwner,
				f.entries["E6"]: authorization.PermissionOwner,
				f.entries["E7"]: authorization.PermissionOwner,
			},
		},
		{
			name:   "writer",
			userID: f.writerID,
			want: map[int64]authorization.Permission{
				f.entries["E1"]: authorization.PermissionReadWrite,
				f.entries["E3"]: authorization.PermissionReadWrite,
				f.entries["E4"]: authorization.PermissionReadWrite,
			},
		},
		{
			name:   "reader",
			userID: f.readerID,
			want: map[int64]authorization.Permission{
				f.entries["E1"]: authorization.PermissionRead,
				f.entries["E3"]: authorization.PermissionRead,
			},
		},
		{
			name:   "stranger",
			userID: f.strangerID,
			want: map[int64]authorization.Permission{
				f.entries["E8"]: authorization.PermissionOwner,
				f.entries["E9"]: authorization.PermissionOwner,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			allResults := make(
				[]*domain.EntrySearchResult,
				0,
				len(tt.want),
			)

			for offset := int32(0); offset < int32(len(tt.want)); offset++ {
				results := executeAuthorizationSearch(
					t,
					ctx,
					repo,
					tt.userID,
					"Evergreen",
					1,
					offset,
				)

				if len(results) != 1 {
					t.Fatalf(
						"offset %d: expected one authorized result, got %d",
						offset,
						len(results),
					)
				}

				allResults = append(
					allResults,
					results[0],
				)
			}

			assertSearchAuthorizationResults(
				t,
				allResults,
				tt.want,
			)

			exhausted := executeAuthorizationSearch(
				t,
				ctx,
				repo,
				tt.userID,
				"Evergreen",
				1,
				int32(len(tt.want)),
			)

			if len(exhausted) != 0 {
				t.Errorf(
					"expected exhausted page, got %d results",
					len(exhausted),
				)
			}
		})
	}
}
