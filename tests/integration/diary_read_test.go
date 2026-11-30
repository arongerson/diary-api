//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"diary-api/internal/modules/diary/dto"
	"diary-api/tests/testutil"
)

func diaryByIDRequest(
	router http.Handler,
	token string,
	diaryID int64,
) *httptest.ResponseRecorder {
	path := "/api/v1/diaries/" +
		strconv.FormatInt(diaryID, 10)

	return authenticatedRequest(
		router,
		http.MethodGet,
		path,
		token,
	)
}

func listDiariesRequest(
	router http.Handler,
	token string,
	query string,
) *httptest.ResponseRecorder {
	return authenticatedRequest(
		router,
		http.MethodGet,
		"/api/v1/diaries"+query,
		token,
	)
}

func readDiaryList(
	t *testing.T,
	recorder *httptest.ResponseRecorder,
) dto.DiaryListResponse {
	t.Helper()

	assertLoginStatus(
		t,
		recorder,
		http.StatusOK,
	)

	var body struct {
		Data dto.DiaryListResponse `json:"data"`
	}

	if err := json.Unmarshal(
		recorder.Body.Bytes(),
		&body,
	); err != nil {
		t.Fatal(err)
	}

	if body.Data.Items == nil {
		t.Fatal("items must not be null")
	}

	return body.Data
}

func assertDiaryIDs(
	t *testing.T,
	items []dto.DiaryResponse,
	expected ...int64,
) {
	t.Helper()

	if len(items) != len(expected) {
		t.Fatalf(
			"expected %d diaries, got %d",
			len(expected),
			len(items),
		)
	}

	for i, id := range expected {
		if items[i].ID != id {
			t.Fatalf(
				"position %d: expected diary %d, got %d",
				i,
				id,
				items[i].ID,
			)
		}
	}
}

func TestDiaryReadIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	router, manager := newDiaryTestRouter(t, db)

	registerLoginTestUser(t, router, "alice")
	registerLoginTestUser(t, router, "bob")
	registerLoginTestUser(t, router, "charlie")

	login := func(username string) string {
		t.Helper()

		tokens := readRefreshTestTokens(
			t,
			loginRequest(
				router,
				username,
				loginTestPassword,
			),
		)

		return tokens.AccessToken
	}

	aliceToken := login("alice")
	bobToken := login("bob")
	charlieToken := login("charlie")

	aliceIdentity, err := manager.ValidateAccessToken(
		aliceToken,
	)

	if err != nil {
		t.Fatal(err)
	}

	bobIdentity, err := manager.ValidateAccessToken(
		bobToken,
	)

	if err != nil {
		t.Fatal(err)
	}

	create := func(
		token string,
		body string,
	) dto.DiaryResponse {
		t.Helper()

		return readCreatedDiary(
			t,
			createDiaryRequest(
				router,
				token,
				body,
			),
		)
	}

	privateDiary := create(
		aliceToken,
		`{"name":"Alice Private","isPrivate":true}`,
	)

	sharedDiary := create(
		aliceToken,
		`{"name":"Alice Shared","isPrivate":false}`,
	)

	unsharedDiary := create(
		aliceToken,
		`{"name":"Alice Unshared","isPrivate":false}`,
	)

	deletedDiary := create(
		aliceToken,
		`{"name":"Alice Deleted"}`,
	)

	bobDiary := create(
		bobToken,
		`{"name":"Bob Private"}`,
	)

	// Assign identical creation timestamps so the
	// secondary ID sort order is explicitly tested.
	_, err = db.ExecContext(
		t.Context(),
		`UPDATE diaries
         SET created_at = '2026-01-01 00:00:00.000000'`,
	)

	if err != nil {
		t.Fatal(err)
	}

	// Grant Bob READ access to Alice's shared diary.
	// Also grant access to her private diary to verify
	// that the private flag overrides permissions.
	for _, diaryID := range []int64{
		sharedDiary.ID,
		privateDiary.ID,
	} {
		_, err := db.ExecContext(
			t.Context(),
			`INSERT INTO diary_access (
                diary_id,
                user_id,
                permission,
                granted_by
             )
             VALUES (?, ?, 'READ', ?)`,
			diaryID,
			bobIdentity.UserID,
			aliceIdentity.UserID,
		)

		if err != nil {
			t.Fatal(err)
		}
	}

	// Soft-delete Alice's fourth diary.
	_, err = db.ExecContext(
		t.Context(),
		`UPDATE diaries
         SET deleted_at = CURRENT_TIMESTAMP(6)
         WHERE id = ?`,
		deletedDiary.ID,
	)

	if err != nil {
		t.Fatal(err)
	}

	t.Run("owner_can_retrieve_private_diary",
		func(t *testing.T) {
			recorder := diaryByIDRequest(
				router,
				aliceToken,
				privateDiary.ID,
			)

			assertLoginStatus(
				t,
				recorder,
				http.StatusOK,
			)

			var body struct {
				Data dto.DiaryResponse `json:"data"`
			}

			if err := json.Unmarshal(
				recorder.Body.Bytes(),
				&body,
			); err != nil {
				t.Fatal(err)
			}

			if body.Data.ID != privateDiary.ID ||
				body.Data.OwnerID != aliceIdentity.UserID ||
				!body.Data.IsPrivate {
				t.Error("incorrect private diary")
			}
		},
	)

	t.Run("read_permission_grants_access",
		func(t *testing.T) {
			assertLoginStatus(
				t,
				diaryByIDRequest(
					router,
					bobToken,
					sharedDiary.ID,
				),
				http.StatusOK,
			)
		},
	)

	t.Run("private_flag_overrides_permission",
		func(t *testing.T) {
			assertLoginStatus(
				t,
				diaryByIDRequest(
					router,
					bobToken,
					privateDiary.ID,
				),
				http.StatusNotFound,
			)
		},
	)

	t.Run("shareable_does_not_mean_public",
		func(t *testing.T) {
			assertLoginStatus(
				t,
				diaryByIDRequest(
					router,
					bobToken,
					unsharedDiary.ID,
				),
				http.StatusNotFound,
			)
		},
	)

	t.Run("unrelated_user_cannot_access_shared_diary",
		func(t *testing.T) {
			assertLoginStatus(
				t,
				diaryByIDRequest(
					router,
					charlieToken,
					sharedDiary.ID,
				),
				http.StatusNotFound,
			)
		},
	)

	t.Run("deleted_diary_inaccessible_to_owner",
		func(t *testing.T) {
			assertLoginStatus(
				t,
				diaryByIDRequest(
					router,
					aliceToken,
					deletedDiary.ID,
				),
				http.StatusNotFound,
			)
		},
	)

	t.Run("nonexistent_diary",
		func(t *testing.T) {
			assertLoginStatus(
				t,
				diaryByIDRequest(
					router,
					aliceToken,
					999999999,
				),
				http.StatusNotFound,
			)
		},
	)

	t.Run("unauthenticated_retrieval",
		func(t *testing.T) {
			req := httptest.NewRequest(
				http.MethodGet,
				"/api/v1/diaries/"+
					strconv.FormatInt(privateDiary.ID, 10),
				nil,
			)

			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, req)

			assertLoginStatus(
				t,
				recorder,
				http.StatusUnauthorized,
			)
		},
	)

	t.Run("alice_lists_only_owned_diaries",
		func(t *testing.T) {
			result := readDiaryList(
				t,
				listDiariesRequest(
					router,
					aliceToken,
					"",
				),
			)

			assertDiaryIDs(
				t,
				result.Items,
				unsharedDiary.ID,
				sharedDiary.ID,
				privateDiary.ID,
			)

			if result.Pagination.HasMore {
				t.Error("unexpected additional page")
			}

			if result.Pagination.Limit != 20 {
				t.Error("incorrect default limit")
			}
		},
	)

	t.Run("bob_lists_owned_and_shared_diaries",
		func(t *testing.T) {
			result := readDiaryList(
				t,
				listDiariesRequest(
					router,
					bobToken,
					"",
				),
			)

			assertDiaryIDs(
				t,
				result.Items,
				bobDiary.ID,
				sharedDiary.ID,
			)
		},
	)

	t.Run("charlie_receives_empty_list",
		func(t *testing.T) {
			result := readDiaryList(
				t,
				listDiariesRequest(
					router,
					charlieToken,
					"",
				),
			)

			assertDiaryIDs(t, result.Items)

			if result.Pagination.HasMore {
				t.Error("unexpected additional page")
			}
		},
	)

	t.Run("first_page",
		func(t *testing.T) {
			result := readDiaryList(
				t,
				listDiariesRequest(
					router,
					aliceToken,
					"?limit=2&offset=0",
				),
			)

			assertDiaryIDs(
				t,
				result.Items,
				unsharedDiary.ID,
				sharedDiary.ID,
			)

			if !result.Pagination.HasMore {
				t.Error("expected additional page")
			}

			if result.Pagination.Limit != 2 ||
				result.Pagination.Offset != 0 {
				t.Error("incorrect pagination metadata")
			}
		},
	)

	t.Run("second_page",
		func(t *testing.T) {
			result := readDiaryList(
				t,
				listDiariesRequest(
					router,
					aliceToken,
					"?limit=2&offset=2",
				),
			)

			assertDiaryIDs(
				t,
				result.Items,
				privateDiary.ID,
			)

			if result.Pagination.HasMore {
				t.Error("unexpected additional page")
			}

			if result.Pagination.Offset != 2 {
				t.Error("incorrect offset")
			}
		},
	)

	t.Run("offset_beyond_results",
		func(t *testing.T) {
			result := readDiaryList(
				t,
				listDiariesRequest(
					router,
					aliceToken,
					"?limit=2&offset=100",
				),
			)

			assertDiaryIDs(t, result.Items)

			if result.Pagination.HasMore {
				t.Error("unexpected additional page")
			}
		},
	)

	t.Run("invalid_pagination",
		func(t *testing.T) {
			assertLoginStatus(
				t,
				listDiariesRequest(
					router,
					aliceToken,
					"?limit=101",
				),
				http.StatusBadRequest,
			)
		},
	)

	t.Run("read_write_permission_grants_access",
		func(t *testing.T) {
			_, err := db.ExecContext(
				t.Context(),
				`UPDATE diary_access
                 SET permission = 'READ_WRITE'
                 WHERE diary_id = ?
                   AND user_id = ?`,
				sharedDiary.ID,
				bobIdentity.UserID,
			)

			if err != nil {
				t.Fatal(err)
			}

			assertLoginStatus(
				t,
				diaryByIDRequest(
					router,
					bobToken,
					sharedDiary.ID,
				),
				http.StatusOK,
			)
		},
	)

	t.Run("permission_revocation_removes_access",
		func(t *testing.T) {
			_, err := db.ExecContext(
				t.Context(),
				`DELETE FROM diary_access
                 WHERE diary_id = ?
                   AND user_id = ?`,
				sharedDiary.ID,
				bobIdentity.UserID,
			)

			if err != nil {
				t.Fatal(err)
			}

			assertLoginStatus(
				t,
				diaryByIDRequest(
					router,
					bobToken,
					sharedDiary.ID,
				),
				http.StatusNotFound,
			)

			result := readDiaryList(
				t,
				listDiariesRequest(
					router,
					bobToken,
					"",
				),
			)

			assertDiaryIDs(
				t,
				result.Items,
				bobDiary.ID,
			)
		},
	)

	t.Run("revoked_session_cannot_read_diaries",
		func(t *testing.T) {
			assertLoginStatus(
				t,
				authenticatedRequest(
					router,
					http.MethodPost,
					"/api/v1/auth/logout",
					aliceToken,
				),
				http.StatusNoContent,
			)

			assertLoginStatus(
				t,
				diaryByIDRequest(
					router,
					aliceToken,
					privateDiary.ID,
				),
				http.StatusUnauthorized,
			)

			assertLoginStatus(
				t,
				listDiariesRequest(
					router,
					aliceToken,
					"",
				),
				http.StatusUnauthorized,
			)
		},
	)
}
