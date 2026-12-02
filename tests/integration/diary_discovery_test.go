//go:build integration

package integration

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"diary-api/internal/modules/diary/dto"
	"diary-api/tests/testutil"
)

type discoveryFixture struct {
	ID         int64
	Permission string
}

func TestDiaryDiscoveryIntegration(t *testing.T) {

	db := testutil.NewMySQL(t)

	router, _ := newDiaryTestRouter(t, db)

	// --------------------------------------------------
	// 1. Register and authenticate users
	// --------------------------------------------------

	createUser := func(username string) string {
		t.Helper()

		registerLoginTestUser(t, router, username)

		recorder := loginRequest(
			router,
			username,
			loginTestPassword,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusOK,
		)

		return readRefreshTestTokens(
			t,
			recorder,
		).AccessToken
	}

	actorToken := createUser("filteractor")
	ownerToken := createUser("filterowner")
	strangerToken := createUser("filterstranger")
	collaboratorToken := createUser("filtercollaborator")

	getUserID := func(username string) int64 {
		t.Helper()

		var id int64

		err := db.QueryRowContext(
			t.Context(),
			`SELECT id FROM users WHERE username = ?`,
			username,
		).Scan(&id)

		if err != nil {
			t.Fatalf(
				"find user %s: %v",
				username,
				err,
			)
		}

		return id
	}

	actorID := getUserID("filteractor")
	ownerID := getUserID("filterowner")
	collaboratorID := getUserID("filtercollaborator")

	// --------------------------------------------------
	// 2. Create diary fixtures
	// --------------------------------------------------

	createDiary := func(
		token string,
		name string,
		isPrivate bool,
	) dto.DiaryResponse {

		t.Helper()

		body, err := json.Marshal(
			map[string]any{
				"name":      name,
				"isPrivate": isPrivate,
			},
		)

		if err != nil {
			t.Fatal(err)
		}

		recorder := createDiaryRequest(
			router,
			token,
			string(body),
		)

		return readCreatedDiary(t, recorder)
	}

	personal := createDiary(
		actorToken,
		"Personal diary",
		true,
	)

	travel := createDiary(
		ownerToken,
		"Travel diary",
		false,
	)

	project := createDiary(
		ownerToken,
		"Project diary",
		false,
	)

	family := createDiary(
		actorToken,
		"Family diary",
		false,
	)

	history := createDiary(
		ownerToken,
		"History diary",
		false,
	)

	planning := createDiary(
		ownerToken,
		"Planning diary",
		false,
	)

	privateShared := createDiary(
		ownerToken,
		"Private shared diary",
		false,
	)

	deletedShared := createDiary(
		ownerToken,
		"Deleted shared diary",
		false,
	)

	unrelated := createDiary(
		strangerToken,
		"Unrelated diary",
		false,
	)

	// --------------------------------------------------
	// 3. Establish access grants
	// --------------------------------------------------

	grant := func(
		diaryID int64,
		userID int64,
		grantedBy int64,
		permission string,
	) {

		t.Helper()

		executeDiscoverySQL(
			t,
			db,
			`INSERT INTO diary_access
				(diary_id, user_id, permission, granted_by)
			 VALUES (?, ?, ?, ?)`,
			diaryID,
			userID,
			permission,
			grantedBy,
		)
	}

	grant(travel.ID, actorID, ownerID, "READ")
	grant(history.ID, actorID, ownerID, "READ")

	grant(project.ID, actorID, ownerID, "READ_WRITE")
	grant(planning.ID, actorID, ownerID, "READ_WRITE")

	grant(privateShared.ID, actorID, ownerID, "READ_WRITE")
	grant(deletedShared.ID, actorID, ownerID, "READ")

	grant(family.ID, collaboratorID, actorID, "READ")

	// Make a previously shared diary private.
	// Its access grant deliberately remains in the database.

	executeDiscoverySQL(
		t,
		db,
		`UPDATE diaries
		 SET is_private = TRUE
		 WHERE id = ?`,
		privateShared.ID,
	)

	// Soft-delete a shared diary while retaining its grant.

	executeDiscoverySQL(
		t,
		db,
		`UPDATE diaries
		 SET deleted_at = CURRENT_TIMESTAMP(6)
		 WHERE id = ?`,
		deletedShared.ID,
	)

	// Give every diary the same creation timestamp.
	// This makes ID DESC the deterministic tie-breaker.

	executeDiscoverySQL(
		t,
		db,
		`UPDATE diaries
		 SET created_at = '2026-01-01 12:00:00.000000'`,
	)

	// --------------------------------------------------
	// 4. Define expected records
	// --------------------------------------------------

	personalResult := discoveryFixture{
		personal.ID, "OWNER",
	}

	familyResult := discoveryFixture{
		family.ID, "OWNER",
	}

	travelResult := discoveryFixture{
		travel.ID, "READ",
	}

	historyResult := discoveryFixture{
		history.ID, "READ",
	}

	projectResult := discoveryFixture{
		project.ID, "READ_WRITE",
	}

	planningResult := discoveryFixture{
		planning.ID, "READ_WRITE",
	}

	allResults := []discoveryFixture{
		planningResult,
		historyResult,
		familyResult,
		projectResult,
		travelResult,
		personalResult,
	}

	ownedResults := []discoveryFixture{
		familyResult,
		personalResult,
	}

	sharedResults := []discoveryFixture{
		planningResult,
		historyResult,
		projectResult,
		travelResult,
	}

	readResults := []discoveryFixture{
		historyResult,
		travelResult,
	}

	writeResults := []discoveryFixture{
		planningResult,
		projectResult,
	}

	// --------------------------------------------------
	// 5. Verify the complete filter matrix
	// --------------------------------------------------

	t.Run("filter_matrix", func(t *testing.T) {

		tests := []struct {
			name       string
			scope      string
			permission string
			expected   []discoveryFixture
		}{
			{
				"all_without_permission",
				"all", "", allResults,
			},
			{
				"all_owner",
				"all", "OWNER", ownedResults,
			},
			{
				"all_read",
				"all", "READ", readResults,
			},
			{
				"all_read_write",
				"all", "READ_WRITE", writeResults,
			},
			{
				"owned_without_permission",
				"owned", "", ownedResults,
			},
			{
				"owned_owner",
				"owned", "OWNER", ownedResults,
			},
			{
				"owned_read",
				"owned", "READ", nil,
			},
			{
				"owned_read_write",
				"owned", "READ_WRITE", nil,
			},
			{
				"shared_without_permission",
				"shared", "", sharedResults,
			},
			{
				"shared_owner",
				"shared", "OWNER", nil,
			},
			{
				"shared_read",
				"shared", "READ", readResults,
			},
			{
				"shared_read_write",
				"shared", "READ_WRITE", writeResults,
			},
		}

		for _, tt := range tests {

			t.Run(tt.name, func(t *testing.T) {

				query := url.Values{}

				query.Set("scope", tt.scope)

				if tt.permission != "" {
					query.Set(
						"permission",
						tt.permission,
					)
				}

				recorder := listDiariesRequest(
					router,
					actorToken,
					"?"+query.Encode(),
				)

				result := readDiaryList(t, recorder)

				assertDiscoveryPage(
					t,
					result,
					tt.expected,
					20,
					0,
					false,
				)
			})
		}
	})

	// --------------------------------------------------
	// 6. Verify default behavior
	// --------------------------------------------------

	t.Run("default_discovery", func(t *testing.T) {

		result := readDiaryList(
			t,
			listDiariesRequest(
				router,
				actorToken,
				"",
			),
		)

		assertDiscoveryPage(
			t,
			result,
			allResults,
			20,
			0,
			false,
		)
	})

	// --------------------------------------------------
	// 7. Verify pagination after filtering
	// --------------------------------------------------

	t.Run("filtered_pagination", func(t *testing.T) {

		tests := []struct {
			name     string
			query    string
			expected []discoveryFixture
			limit    int32
			offset   int32
			hasMore  bool
		}{
			{
				"shared_first_page",
				"?scope=shared&limit=2&offset=0",
				sharedResults[:2],
				2, 0, true,
			},
			{
				"shared_second_page",
				"?scope=shared&limit=2&offset=2",
				sharedResults[2:],
				2, 2, false,
			},
			{
				"shared_offset_beyond_results",
				"?scope=shared&limit=2&offset=10",
				nil,
				2, 10, false,
			},
			{
				"owned_first_page",
				"?scope=owned&limit=1&offset=0",
				ownedResults[:1],
				1, 0, true,
			},
			{
				"owned_last_page",
				"?scope=owned&limit=1&offset=1",
				ownedResults[1:],
				1, 1, false,
			},
			{
				"read_first_page",
				"?permission=READ&limit=1&offset=0",
				readResults[:1],
				1, 0, true,
			},
			{
				"read_last_page",
				"?permission=READ&limit=1&offset=1",
				readResults[1:],
				1, 1, false,
			},
			{
				"combined_filters_first_page",
				"?scope=shared&permission=READ_WRITE&limit=1",
				writeResults[:1],
				1, 0, true,
			},
			{
				"combined_filters_last_page",
				"?scope=shared&permission=READ_WRITE&limit=1&offset=1",
				writeResults[1:],
				1, 1, false,
			},
			{
				"incompatible_filters_with_pagination",
				"?scope=owned&permission=READ&limit=1",
				nil,
				1, 0, false,
			},
			{
				"maximum_page_size",
				"?limit=100",
				allResults,
				100, 0, false,
			},
		}

		for _, tt := range tests {

			t.Run(tt.name, func(t *testing.T) {

				result := readDiaryList(
					t,
					listDiariesRequest(
						router,
						actorToken,
						tt.query,
					),
				)

				assertDiscoveryPage(
					t,
					result,
					tt.expected,
					tt.limit,
					tt.offset,
					tt.hasMore,
				)
			})
		}
	})

	// --------------------------------------------------
	// 8. Verify actor isolation
	// --------------------------------------------------

	t.Run("actor_isolation", func(t *testing.T) {

		t.Run("stranger_only_sees_own_diary", func(t *testing.T) {

			result := readDiaryList(
				t,
				listDiariesRequest(
					router,
					strangerToken,
					"",
				),
			)

			assertDiscoveryPage(
				t,
				result,
				[]discoveryFixture{
					{unrelated.ID, "OWNER"},
				},
				20, 0, false,
			)
		})

		t.Run("stranger_has_no_shared_diaries", func(t *testing.T) {

			result := readDiaryList(
				t,
				listDiariesRequest(
					router,
					strangerToken,
					"?scope=shared",
				),
			)

			assertDiscoveryPage(
				t,
				result,
				nil,
				20, 0, false,
			)
		})

		t.Run("collaborator_sees_only_granted_diary", func(t *testing.T) {

			result := readDiaryList(
				t,
				listDiariesRequest(
					router,
					collaboratorToken,
					"",
				),
			)

			assertDiscoveryPage(
				t,
				result,
				[]discoveryFixture{
					{family.ID, "READ"},
				},
				20, 0, false,
			)
		})

		t.Run("owner_can_see_private_but_not_deleted", func(t *testing.T) {

			result := readDiaryList(
				t,
				listDiariesRequest(
					router,
					ownerToken,
					"?scope=owned",
				),
			)

			assertDiscoveryPage(
				t,
				result,
				[]discoveryFixture{
					{privateShared.ID, "OWNER"},
					{planning.ID, "OWNER"},
					{history.ID, "OWNER"},
					{project.ID, "OWNER"},
					{travel.ID, "OWNER"},
				},
				20, 0, false,
			)
		})
	})

	// --------------------------------------------------
	// 9. Verify permission and resource state changes
	// --------------------------------------------------

	// These subtests intentionally run sequentially.
	// Each operation changes the shared fixture state.

	t.Run("immediate_authorization_changes", func(t *testing.T) {

		assertFilter := func(
			t *testing.T,
			query string,
			expected []discoveryFixture,
		) {

			t.Helper()

			result := readDiaryList(
				t,
				listDiariesRequest(
					router,
					actorToken,
					query,
				),
			)

			assertDiscoveryPage(
				t,
				result,
				expected,
				20, 0, false,
			)
		}

		t.Run("downgrade_read_write_to_read", func(t *testing.T) {

			executeDiscoverySQL(
				t,
				db,
				`UPDATE diary_access
				 SET permission = 'READ'
				 WHERE diary_id = ? AND user_id = ?`,
				project.ID,
				actorID,
			)

			assertFilter(
				t,
				"?permission=READ_WRITE",
				[]discoveryFixture{
					planningResult,
				},
			)

			assertFilter(
				t,
				"?permission=READ",
				[]discoveryFixture{
					historyResult,
					{project.ID, "READ"},
					travelResult,
				},
			)
		})

		t.Run("upgrade_read_to_read_write", func(t *testing.T) {

			executeDiscoverySQL(
				t,
				db,
				`UPDATE diary_access
				 SET permission = 'READ_WRITE'
				 WHERE diary_id = ? AND user_id = ?`,
				project.ID,
				actorID,
			)

			assertFilter(
				t,
				"?permission=READ_WRITE",
				writeResults,
			)

			assertFilter(
				t,
				"?permission=READ",
				readResults,
			)
		})

		t.Run("revoke_access", func(t *testing.T) {

			executeDiscoverySQL(
				t,
				db,
				`DELETE FROM diary_access
				 WHERE diary_id = ? AND user_id = ?`,
				project.ID,
				actorID,
			)

			assertFilter(
				t,
				"?scope=shared",
				[]discoveryFixture{
					planningResult,
					historyResult,
					travelResult,
				},
			)

			assertFilter(
				t,
				"?permission=READ_WRITE",
				[]discoveryFixture{
					planningResult,
				},
			)
		})

		t.Run("private_diary_hides_existing_grant", func(t *testing.T) {

			executeDiscoverySQL(
				t,
				db,
				`UPDATE diaries
				 SET is_private = TRUE
				 WHERE id = ?`,
				planning.ID,
			)

			assertFilter(
				t,
				"?scope=shared",
				readResults,
			)

			assertFilter(
				t,
				"?permission=READ_WRITE",
				nil,
			)
		})

		t.Run("shareable_diary_restores_existing_grant", func(t *testing.T) {

			executeDiscoverySQL(
				t,
				db,
				`UPDATE diaries
				 SET is_private = FALSE
				 WHERE id = ?`,
				planning.ID,
			)

			assertFilter(
				t,
				"?permission=READ_WRITE",
				[]discoveryFixture{
					planningResult,
				},
			)
		})

		t.Run("soft_delete_hides_shared_diary", func(t *testing.T) {

			executeDiscoverySQL(
				t,
				db,
				`UPDATE diaries
				 SET deleted_at = CURRENT_TIMESTAMP(6)
				 WHERE id = ?`,
				planning.ID,
			)

			assertFilter(
				t,
				"?scope=shared",
				readResults,
			)

			assertFilter(
				t,
				"?permission=READ_WRITE",
				nil,
			)
		})

		t.Run("soft_delete_hides_owned_diary", func(t *testing.T) {

			executeDiscoverySQL(
				t,
				db,
				`UPDATE diaries
				 SET deleted_at = CURRENT_TIMESTAMP(6)
				 WHERE id = ?`,
				family.ID,
			)

			assertFilter(
				t,
				"?scope=owned",
				[]discoveryFixture{
					personalResult,
				},
			)

			assertFilter(
				t,
				"",
				[]discoveryFixture{
					historyResult,
					travelResult,
					personalResult,
				},
			)
		})
	})
}

func executeDiscoverySQL(
	t *testing.T,
	db *sql.DB,
	query string,
	args ...any,
) {

	t.Helper()

	_, err := db.ExecContext(
		t.Context(),
		query,
		args...,
	)

	if err != nil {
		t.Fatalf(
			"execute discovery fixture SQL: %v",
			err,
		)
	}
}

func assertDiscoveryPage(
	t *testing.T,
	result dto.DiaryListResponse,
	expected []discoveryFixture,
	limit int32,
	offset int32,
	hasMore bool,
) {

	t.Helper()

	if result.Items == nil {
		t.Fatal("expected non-nil items array")
	}

	if len(result.Items) != len(expected) {
		t.Fatalf(
			"expected %d diaries, got %d: %+v",
			len(expected),
			len(result.Items),
			result.Items,
		)
	}

	for i, want := range expected {

		actual := result.Items[i]

		if actual.ID != want.ID {
			t.Errorf(
				"item %d: expected diary ID %d, got %d",
				i,
				want.ID,
				actual.ID,
			)
		}

		if actual.EffectivePermission != want.Permission {
			t.Errorf(
				"diary %d: expected permission %s, got %s",
				actual.ID,
				want.Permission,
				actual.EffectivePermission,
			)
		}
	}

	if result.Pagination.Limit != limit {
		t.Errorf(
			"expected limit %d, got %d",
			limit,
			result.Pagination.Limit,
		)
	}

	if result.Pagination.Offset != offset {
		t.Errorf(
			"expected offset %d, got %d",
			offset,
			result.Pagination.Offset,
		)
	}

	if result.Pagination.HasMore != hasMore {
		t.Errorf(
			"expected hasMore=%t, got %t",
			hasMore,
			result.Pagination.HasMore,
		)
	}
}
