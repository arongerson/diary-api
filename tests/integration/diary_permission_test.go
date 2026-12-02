//go:build integration

package integration

import (
	"net/http"
	"testing"

	"diary-api/internal/modules/diary/dto"
	"diary-api/tests/testutil"
)

func TestDiaryEffectivePermissionIntegration(
	t *testing.T,
) {

	db := testutil.NewMySQL(t)

	router, manager := newDiaryTestRouter(t, db)

	usernames := []string{
		"discoveryowner",
		"discoverywriter",
		"discoveryreader",
		"discoverystranger",
	}

	tokens := make(map[string]string)
	userIDs := make(map[string]int64)

	// 1. Register and authenticate users.

	for _, username := range usernames {

		registerLoginTestUser(
			t,
			router,
			username,
		)

		token := readRefreshTestTokens(
			t,
			loginRequest(
				router,
				username,
				loginTestPassword,
			),
		).AccessToken

		identity, err :=
			manager.ValidateAccessToken(token)

		if err != nil {
			t.Fatal(err)
		}

		tokens[username] = token
		userIDs[username] = identity.UserID
	}

	ownerToken := tokens["discoveryowner"]
	writerToken := tokens["discoverywriter"]
	readerToken := tokens["discoveryreader"]
	strangerToken := tokens["discoverystranger"]

	ownerID := userIDs["discoveryowner"]
	writerID := userIDs["discoverywriter"]
	readerID := userIDs["discoveryreader"]

	// 2. Create a shareable diary.

	diary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			ownerToken,
			`{
                "name": "Discovery Diary",
                "isPrivate": false
            }`,
		),
	)

	// 3. Verify the creation response.

	t.Run("creation_returns_owner", func(t *testing.T) {

		assertEffectivePermission(
			t,
			diary,
			"OWNER",
		)
	})

	// 4. Establish collaborator grants.

	grants := map[int64]string{
		writerID: "READ_WRITE",
		readerID: "READ",
	}

	for userID, permission := range grants {

		_, err := db.ExecContext(
			t.Context(),
			`INSERT INTO diary_access (
                diary_id,
                user_id,
                permission,
                granted_by
            ) VALUES (?, ?, ?, ?)`,
			diary.ID,
			userID,
			permission,
			ownerID,
		)

		if err != nil {
			t.Fatal(err)
		}
	}

	// 5. Verify individual diary retrieval.

	tests := []struct {
		name       string
		token      string
		permission string
	}{
		{
			name:       "owner_retrieval",
			token:      ownerToken,
			permission: "OWNER",
		},
		{
			name:       "writer_retrieval",
			token:      writerToken,
			permission: "READ_WRITE",
		},
		{
			name:       "reader_retrieval",
			token:      readerToken,
			permission: "READ",
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			result := readMutatedDiary(
				t,
				diaryByIDRequest(
					router,
					tt.token,
					diary.ID,
				),
			)

			assertEffectivePermission(
				t,
				result,
				tt.permission,
			)
		})
	}

	// 6. Verify diary listing.

	for _, tt := range tests {

		t.Run(
			tt.name+"_list",
			func(t *testing.T) {

				page := readDiaryList(
					t,
					listDiariesRequest(
						router,
						tt.token,
						"?limit=20&offset=0",
					),
				)

				if len(page.Items) != 1 {

					t.Fatalf(
						"expected one diary, got %d",
						len(page.Items),
					)
				}

				if page.Items[0].ID != diary.ID {

					t.Fatalf(
						"unexpected diary ID: %d",
						page.Items[0].ID,
					)
				}

				assertEffectivePermission(
					t,
					page.Items[0],
					tt.permission,
				)
			},
		)
	}

	// 7. Verify inaccessible diaries are excluded.

	t.Run("stranger_cannot_retrieve", func(t *testing.T) {

		assertLoginStatus(
			t,
			diaryByIDRequest(
				router,
				strangerToken,
				diary.ID,
			),
			http.StatusNotFound,
		)
	})

	t.Run("stranger_list_is_empty", func(t *testing.T) {

		page := readDiaryList(
			t,
			listDiariesRequest(
				router,
				strangerToken,
				"",
			),
		)

		if len(page.Items) != 0 {

			t.Fatalf(
				"expected empty list, got %d diaries",
				len(page.Items),
			)
		}
	})

	// 8. Verify owner permission after updating.

	t.Run("update_returns_owner", func(t *testing.T) {

		result := readMutatedDiary(
			t,
			mutateDiaryRequest(
				router,
				http.MethodPatch,
				ownerToken,
				diary.ID,
				`{"name":"Updated Discovery Diary"}`,
			),
		)

		assertEffectivePermission(
			t,
			result,
			"OWNER",
		)
	})

	// 9. Verify immediate permission downgrade.

	t.Run("downgrade_updates_permission", func(t *testing.T) {

		_, err := db.ExecContext(
			t.Context(),
			`UPDATE diary_access
             SET permission = 'READ'
             WHERE diary_id = ?
               AND user_id = ?`,
			diary.ID,
			writerID,
		)

		if err != nil {
			t.Fatal(err)
		}

		result := readMutatedDiary(
			t,
			diaryByIDRequest(
				router,
				writerToken,
				diary.ID,
			),
		)

		assertEffectivePermission(
			t,
			result,
			"READ",
		)

		page := readDiaryList(
			t,
			listDiariesRequest(
				router,
				writerToken,
				"",
			),
		)

		if len(page.Items) != 1 {
			t.Fatal("expected one accessible diary")
		}

		assertEffectivePermission(
			t,
			page.Items[0],
			"READ",
		)
	})

	// 10. Verify immediate permission upgrade.

	t.Run("upgrade_updates_permission", func(t *testing.T) {

		_, err := db.ExecContext(
			t.Context(),
			`UPDATE diary_access
             SET permission = 'READ_WRITE'
             WHERE diary_id = ?
               AND user_id = ?`,
			diary.ID,
			writerID,
		)

		if err != nil {
			t.Fatal(err)
		}

		result := readMutatedDiary(
			t,
			diaryByIDRequest(
				router,
				writerToken,
				diary.ID,
			),
		)

		assertEffectivePermission(
			t,
			result,
			"READ_WRITE",
		)
	})

	// 11. Verify private diary restrictions.

	t.Run("private_diary_suppresses_grants", func(t *testing.T) {

		result := readMutatedDiary(
			t,
			mutateDiaryRequest(
				router,
				http.MethodPatch,
				ownerToken,
				diary.ID,
				`{"isPrivate":true}`,
			),
		)

		assertEffectivePermission(
			t,
			result,
			"OWNER",
		)

		for _, token := range []string{
			writerToken,
			readerToken,
		} {

			assertLoginStatus(
				t,
				diaryByIDRequest(
					router,
					token,
					diary.ID,
				),
				http.StatusNotFound,
			)

			page := readDiaryList(
				t,
				listDiariesRequest(
					router,
					token,
					"",
				),
			)

			if len(page.Items) != 0 {
				t.Fatal("private diary exposed")
			}
		}
	})

	// 12. Verify dormant grants reactivate.

	t.Run("sharing_restores_permissions", func(t *testing.T) {

		result := readMutatedDiary(
			t,
			mutateDiaryRequest(
				router,
				http.MethodPatch,
				ownerToken,
				diary.ID,
				`{"isPrivate":false}`,
			),
		)

		assertEffectivePermission(
			t,
			result,
			"OWNER",
		)

		writerDiary := readMutatedDiary(
			t,
			diaryByIDRequest(
				router,
				writerToken,
				diary.ID,
			),
		)

		assertEffectivePermission(
			t,
			writerDiary,
			"READ_WRITE",
		)

		readerDiary := readMutatedDiary(
			t,
			diaryByIDRequest(
				router,
				readerToken,
				diary.ID,
			),
		)

		assertEffectivePermission(
			t,
			readerDiary,
			"READ",
		)
	})

	// 13. Verify access revocation.

	t.Run("revocation_removes_diary", func(t *testing.T) {

		_, err := db.ExecContext(
			t.Context(),
			`DELETE FROM diary_access
             WHERE diary_id = ?
               AND user_id = ?`,
			diary.ID,
			writerID,
		)

		if err != nil {
			t.Fatal(err)
		}

		assertLoginStatus(
			t,
			diaryByIDRequest(
				router,
				writerToken,
				diary.ID,
			),
			http.StatusNotFound,
		)

		page := readDiaryList(
			t,
			listDiariesRequest(
				router,
				writerToken,
				"",
			),
		)

		if len(page.Items) != 0 {
			t.Fatal("revoked diary remains accessible")
		}

		readerDiary := readMutatedDiary(
			t,
			diaryByIDRequest(
				router,
				readerToken,
				diary.ID,
			),
		)

		assertEffectivePermission(
			t,
			readerDiary,
			"READ",
		)
	})

	// 14. Verify soft-deleted diary exclusion.

	t.Run("deleted_diary_is_excluded", func(t *testing.T) {

		assertLoginStatus(
			t,
			mutateDiaryRequest(
				router,
				http.MethodDelete,
				ownerToken,
				diary.ID,
				"",
			),
			http.StatusNoContent,
		)

		for _, token := range tokens {

			assertLoginStatus(
				t,
				diaryByIDRequest(
					router,
					token,
					diary.ID,
				),
				http.StatusNotFound,
			)

			page := readDiaryList(
				t,
				listDiariesRequest(
					router,
					token,
					"",
				),
			)

			if len(page.Items) != 0 {
				t.Fatal("deleted diary exposed")
			}
		}
	})
}

func assertEffectivePermission(
	t *testing.T,
	diary dto.DiaryResponse,
	expected string,
) {

	t.Helper()

	if diary.EffectivePermission != expected {

		t.Errorf(
			"diary %d: expected permission %q, got %q",
			diary.ID,
			expected,
			diary.EffectivePermission,
		)
	}
}
