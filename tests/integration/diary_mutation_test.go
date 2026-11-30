//go:build integration

package integration

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"diary-api/internal/modules/diary/dto"
	"diary-api/tests/testutil"
)

func mutateDiaryRequest(
	router http.Handler,
	method string,
	token string,
	diaryID int64,
	body string,
) *httptest.ResponseRecorder {
	path := "/api/v1/diaries/" +
		strconv.FormatInt(diaryID, 10)

	req := httptest.NewRequest(
		method,
		path,
		strings.NewReader(body),
	)

	req.Header.Set(
		"Content-Type",
		"application/json",
	)

	if token != "" {
		req.Header.Set(
			"Authorization",
			"Bearer "+token,
		)
	}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	return recorder
}

func readMutatedDiary(
	t *testing.T,
	recorder *httptest.ResponseRecorder,
) dto.DiaryResponse {
	t.Helper()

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

	return body.Data
}

func TestDiaryMutationIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	router, manager := newDiaryTestRouter(t, db)

	registerLoginTestUser(
		t,
		router,
		"mutationowner",
	)

	registerLoginTestUser(
		t,
		router,
		"mutationguest",
	)

	login := func(username string) string {
		t.Helper()

		return readRefreshTestTokens(
			t,
			loginRequest(
				router,
				username,
				loginTestPassword,
			),
		).AccessToken
	}

	ownerToken := login("mutationowner")
	guestToken := login("mutationguest")

	ownerIdentity, err := manager.ValidateAccessToken(
		ownerToken,
	)

	if err != nil {
		t.Fatal(err)
	}

	guestIdentity, err := manager.ValidateAccessToken(
		guestToken,
	)

	if err != nil {
		t.Fatal(err)
	}

	diary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			ownerToken,
			`{
                "name":"Original Diary",
                "description":"Original description",
                "isPrivate":false
            }`,
		),
	)

	_, err = db.ExecContext(
		t.Context(),
		`INSERT INTO diary_access (
            diary_id,
            user_id,
            permission,
            granted_by
        )
        VALUES (?, ?, 'READ_WRITE', ?)`,
		diary.ID,
		guestIdentity.UserID,
		ownerIdentity.UserID,
	)

	if err != nil {
		t.Fatal(err)
	}

	update := func(
		token string,
		body string,
	) *httptest.ResponseRecorder {
		return mutateDiaryRequest(
			router,
			http.MethodPatch,
			token,
			diary.ID,
			body,
		)
	}

	deleteDiary := func(
		token string,
	) *httptest.ResponseRecorder {
		return mutateDiaryRequest(
			router,
			http.MethodDelete,
			token,
			diary.ID,
			"",
		)
	}

	t.Run("partial_name_update", func(t *testing.T) {
		result := readMutatedDiary(
			t,
			update(
				ownerToken,
				`{"name":"Updated Diary"}`,
			),
		)

		if result.Name != "Updated Diary" {
			t.Error("name was not updated")
		}

		if result.Description == nil ||
			*result.Description != "Original description" {
			t.Error("omitted description was modified")
		}

		if result.IsPrivate {
			t.Error("omitted privacy was modified")
		}

		if result.OwnerID != ownerIdentity.UserID {
			t.Error("owner was modified")
		}
	})

	t.Run("clear_description", func(t *testing.T) {
		result := readMutatedDiary(
			t,
			update(
				ownerToken,
				`{"description":null}`,
			),
		)

		if result.Description != nil {
			t.Error("description was not cleared")
		}

		var description sql.NullString

		err := db.QueryRowContext(
			t.Context(),
			`SELECT description
             FROM diaries
             WHERE id = ?`,
			diary.ID,
		).Scan(&description)

		if err != nil {
			t.Fatal(err)
		}

		if description.Valid {
			t.Error("database description is not NULL")
		}
	})

	t.Run("set_description", func(t *testing.T) {
		result := readMutatedDiary(
			t,
			update(
				ownerToken,
				`{"description":"New description"}`,
			),
		)

		if result.Description == nil ||
			*result.Description != "New description" {
			t.Error("incorrect description")
		}
	})

	t.Run("unchanged_update_succeeds", func(t *testing.T) {
		assertLoginStatus(
			t,
			update(
				ownerToken,
				`{"name":"Updated Diary"}`,
			),
			http.StatusOK,
		)
	})

	t.Run("shared_user_can_read", func(t *testing.T) {
		assertLoginStatus(
			t,
			diaryByIDRequest(
				router,
				guestToken,
				diary.ID,
			),
			http.StatusOK,
		)
	})

	t.Run("shared_user_cannot_update", func(t *testing.T) {
		assertLoginStatus(
			t,
			update(
				guestToken,
				`{"name":"Unauthorized change"}`,
			),
			http.StatusNotFound,
		)
	})

	t.Run("shared_user_cannot_delete", func(t *testing.T) {
		assertLoginStatus(
			t,
			deleteDiary(guestToken),
			http.StatusNotFound,
		)
	})

	t.Run("make_diary_private", func(t *testing.T) {
		result := readMutatedDiary(
			t,
			update(
				ownerToken,
				`{"isPrivate":true}`,
			),
		)

		if !result.IsPrivate {
			t.Error("diary is not private")
		}

		assertLoginStatus(
			t,
			diaryByIDRequest(
				router,
				guestToken,
				diary.ID,
			),
			http.StatusNotFound,
		)

		list := readDiaryList(
			t,
			listDiariesRequest(
				router,
				guestToken,
				"",
			),
		)

		assertDiaryIDs(t, list.Items)
	})

	t.Run("restore_sharing", func(t *testing.T) {
		result := readMutatedDiary(
			t,
			update(
				ownerToken,
				`{"isPrivate":false}`,
			),
		)

		if result.IsPrivate {
			t.Error("false privacy value was lost")
		}

		assertLoginStatus(
			t,
			diaryByIDRequest(
				router,
				guestToken,
				diary.ID,
			),
			http.StatusOK,
		)
	})

	t.Run("empty_update_rejected", func(t *testing.T) {
		assertLoginStatus(
			t,
			update(ownerToken, `{}`),
			http.StatusBadRequest,
		)
	})

	t.Run("invalid_name_rejected", func(t *testing.T) {
		assertLoginStatus(
			t,
			update(
				ownerToken,
				`{"name":"   "}`,
			),
			http.StatusBadRequest,
		)
	})

	t.Run("ownership_change_rejected", func(t *testing.T) {
		assertLoginStatus(
			t,
			update(
				ownerToken,
				`{"ownerId":999}`,
			),
			http.StatusBadRequest,
		)
	})

	t.Run("unauthenticated_update", func(t *testing.T) {
		assertLoginStatus(
			t,
			update(
				"",
				`{"name":"Unauthorized"}`,
			),
			http.StatusUnauthorized,
		)
	})

	t.Run("unauthenticated_delete", func(t *testing.T) {
		assertLoginStatus(
			t,
			deleteDiary(""),
			http.StatusUnauthorized,
		)
	})

	t.Run("concurrent_partial_updates", func(t *testing.T) {
		start := make(chan struct{})

		results := make(
			chan *httptest.ResponseRecorder,
			2,
		)

		var wg sync.WaitGroup

		bodies := []string{
			`{"name":"Concurrent Name"}`,
			`{"description":"Concurrent Description"}`,
		}

		for _, body := range bodies {
			wg.Add(1)

			go func(body string) {
				defer wg.Done()

				<-start

				results <- update(
					ownerToken,
					body,
				)
			}(body)
		}

		close(start)
		wg.Wait()
		close(results)

		for recorder := range results {
			assertLoginStatus(
				t,
				recorder,
				http.StatusOK,
			)
		}

		result := readMutatedDiary(
			t,
			diaryByIDRequest(
				router,
				ownerToken,
				diary.ID,
			),
		)

		if result.Name != "Concurrent Name" {
			t.Error("concurrent name update was lost")
		}

		if result.Description == nil ||
			*result.Description !=
				"Concurrent Description" {
			t.Error("concurrent description update was lost")
		}
	})

	t.Run("owner_soft_deletes_diary", func(t *testing.T) {
		recorder := deleteDiary(ownerToken)

		assertLoginStatus(
			t,
			recorder,
			http.StatusNoContent,
		)

		if recorder.Body.Len() != 0 {
			t.Error("204 response contains a body")
		}

		var deletedAt sql.NullTime

		err := db.QueryRowContext(
			t.Context(),
			`SELECT deleted_at
             FROM diaries
             WHERE id = ?`,
			diary.ID,
		).Scan(&deletedAt)

		if err != nil {
			t.Fatal(err)
		}

		if !deletedAt.Valid {
			t.Error("diary was not soft-deleted")
		}
	})

	t.Run("deleted_diary_inaccessible", func(t *testing.T) {
		for _, token := range []string{
			ownerToken,
			guestToken,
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

			result := readDiaryList(
				t,
				listDiariesRequest(
					router,
					token,
					"",
				),
			)

			assertDiaryIDs(t, result.Items)
		}
	})

	t.Run("deleted_diary_cannot_be_updated", func(t *testing.T) {
		assertLoginStatus(
			t,
			update(
				ownerToken,
				`{"name":"Restore Diary"}`,
			),
			http.StatusNotFound,
		)
	})

	t.Run("repeated_deletion", func(t *testing.T) {
		assertLoginStatus(
			t,
			deleteDiary(ownerToken),
			http.StatusNotFound,
		)
	})
}
