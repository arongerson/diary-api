//go:build integration

package integration

import (
	"database/sql"
	"diary-api/tests/testutil"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func deleteEntryRequest(
	router http.Handler,
	token string,
	diaryID int64,
	entryID int64,
	version int64,
) *httptest.ResponseRecorder {

	path := fmt.Sprintf(
		"/api/v1/diaries/%d/entries/%d?version=%d",
		diaryID,
		entryID,
		version,
	)

	req := httptest.NewRequest(
		http.MethodDelete,
		path,
		nil,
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

func entryDeleteGetRequest(
	router http.Handler,
	token string,
	path string,
) *httptest.ResponseRecorder {

	req := httptest.NewRequest(
		http.MethodGet,
		path,
		nil,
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

type entryDeletionState struct {
	Version   int64
	UpdatedBy int64
	Title     string
	DeletedAt sql.NullTime
	UpdatedAt sql.NullTime
}

func getEntryDeletionState(
	t *testing.T,
	db *sql.DB,
	entryID int64,
) entryDeletionState {

	t.Helper()

	var state entryDeletionState

	err := db.QueryRowContext(
		t.Context(),
		`SELECT
            version,
            updated_by,
            title,
            deleted_at,
            updated_at
         FROM diary_entries
         WHERE id = ?`,
		entryID,
	).Scan(
		&state.Version,
		&state.UpdatedBy,
		&state.Title,
		&state.DeletedAt,
		&state.UpdatedAt,
	)

	if err != nil {
		t.Fatal(err)
	}

	return state
}

func TestDeleteEntryIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	router, _ := newDiaryTestRouter(t, db)

	username := "entrydeleteowner"

	registerLoginTestUser(t, router, username)

	token := readRefreshTestTokens(
		t,
		loginRequest(
			router,
			username,
			loginTestPassword,
		),
	).AccessToken

	diary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			token,
			`{
                "name":"Deletion Test",
                "isPrivate":true
            }`,
		),
	)

	entry := readCreatedEntry(
		t,
		createEntryRequest(
			router,
			token,
			diary.ID,
			`{
                "title":"Entry to delete",
                "description":"Soft deletion test",
                "occurredAt":"2026-11-29T12:00:00Z",
                "isPrivate":true
            }`,
		),
	)

	// Create a second entry that must remain visible.

	survivingEntry := readCreatedEntry(
		t,
		createEntryRequest(
			router,
			token,
			diary.ID,
			`{
                "title":"Surviving entry",
                "description":"Must not be deleted",
                "occurredAt":"2026-11-29T13:00:00Z",
                "isPrivate":true
            }`,
		),
	)

	entryPath := fmt.Sprintf(
		"/api/v1/diaries/%d/entries/%d",
		diary.ID,
		entry.ID,
	)

	t.Run("initial_state", func(t *testing.T) {
		state := getEntryDeletionState(
			t, db, entry.ID,
		)

		if state.DeletedAt.Valid ||
			state.Version != 1 {

			t.Fatal("incorrect initial state")
		}
	})

	t.Run("missing_authentication", func(t *testing.T) {
		recorder := deleteEntryRequest(
			router,
			"",
			diary.ID,
			entry.ID,
			1,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusUnauthorized,
		)
	})

	t.Run("stale_version", func(t *testing.T) {
		recorder := deleteEntryRequest(
			router,
			token,
			diary.ID,
			entry.ID,
			99,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusConflict,
		)

		state := getEntryDeletionState(
			t, db, entry.ID,
		)

		if state.DeletedAt.Valid ||
			state.Version != 1 {

			t.Error("stale deletion modified entry")
		}
	})

	t.Run("successful_deletion", func(t *testing.T) {
		recorder := deleteEntryRequest(
			router,
			token,
			diary.ID,
			entry.ID,
			1,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusNoContent,
		)

		if recorder.Body.Len() != 0 {
			t.Error("expected empty response body")
		}
	})

	t.Run("verify_database_state", func(t *testing.T) {
		state := getEntryDeletionState(
			t, db, entry.ID,
		)

		if !state.DeletedAt.Valid {
			t.Error("deleted_at was not set")
		}

		if state.Version != 2 {
			t.Errorf(
				"expected version 2, got %d",
				state.Version,
			)
		}

		if state.UpdatedBy != entry.OwnerID {
			t.Error("incorrect updated_by")
		}

		if state.Title != "Entry to delete" {
			t.Error("original content was modified")
		}

		if !state.UpdatedAt.Valid ||
			!state.UpdatedAt.Time.Equal(
				state.DeletedAt.Time,
			) {

			t.Error("incorrect deletion audit timestamps")
		}
	})

	t.Run("deleted_entry_not_retrievable", func(t *testing.T) {
		recorder := entryDeleteGetRequest(
			router,
			token,
			entryPath,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusNotFound,
		)
	})

	t.Run("deleted_entry_not_listed", func(t *testing.T) {
		path := fmt.Sprintf(
			"/api/v1/diaries/%d/entries",
			diary.ID,
		)

		recorder := entryDeleteGetRequest(
			router,
			token,
			path,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusOK,
		)

		var result struct {
			Data struct {
				Items []struct {
					ID int64 `json:"id"`
				} `json:"items"`
			} `json:"data"`
		}

		if err := json.Unmarshal(
			recorder.Body.Bytes(),
			&result,
		); err != nil {
			t.Fatal(err)
		}

		if len(result.Data.Items) != 1 {
			t.Fatalf(
				"expected one visible entry, got %d",
				len(result.Data.Items),
			)
		}

		if result.Data.Items[0].ID != survivingEntry.ID {
			t.Error("incorrect surviving entry")
		}
	})

	t.Run("deleted_entry_cannot_be_updated", func(t *testing.T) {
		recorder := updateEntryRequest(
			router,
			token,
			diary.ID,
			entry.ID,
			`{
                "version":2,
                "title":"Attempted resurrection"
            }`,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusNotFound,
		)
	})

	t.Run("repeated_deletion", func(t *testing.T) {
		before := getEntryDeletionState(
			t, db, entry.ID,
		)

		recorder := deleteEntryRequest(
			router,
			token,
			diary.ID,
			entry.ID,
			2,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusNotFound,
		)

		after := getEntryDeletionState(
			t, db, entry.ID,
		)

		if after.Version != before.Version ||
			!after.DeletedAt.Time.Equal(
				before.DeletedAt.Time,
			) {

			t.Error("repeated deletion modified entry")
		}
	})

	t.Run("surviving_entry_unchanged", func(t *testing.T) {
		state := getEntryDeletionState(
			t, db, survivingEntry.ID,
		)

		if state.DeletedAt.Valid ||
			state.Version != 1 {

			t.Error("unrelated entry was modified")
		}
	})
}

func TestEntryDeleteAuthorization(t *testing.T) {
	db := testutil.NewMySQL(t)

	router, manager := newDiaryTestRouter(t, db)

	usernames := []string{
		"deleteowner",
		"deletewriter",
		"deletereader",
		"deletestranger",
	}

	tokens := make(map[string]string)
	userIDs := make(map[string]int64)

	for _, username := range usernames {
		registerLoginTestUser(t, router, username)

		token := readRefreshTestTokens(
			t,
			loginRequest(
				router,
				username,
				loginTestPassword,
			),
		).AccessToken

		identity, err := manager.ValidateAccessToken(
			token,
		)

		if err != nil {
			t.Fatal(err)
		}

		tokens[username] = token
		userIDs[username] = identity.UserID
	}

	diary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			tokens["deleteowner"],
			`{
                "name":"Deletion Authorization",
                "isPrivate":false
            }`,
		),
	)

	// Sharing endpoints will be implemented in Phase 4.
	// For now, create sharing records directly in MySQL.

	for _, grant := range []struct {
		username   string
		permission string
	}{
		{"deletewriter", "READ_WRITE"},
		{"deletereader", "READ"},
	} {
		_, err := db.ExecContext(
			t.Context(),
			`INSERT INTO diary_access (
                diary_id,
                user_id,
                permission,
                granted_by
            ) VALUES (?, ?, ?, ?)`,
			diary.ID,
			userIDs[grant.username],
			grant.permission,
			userIDs["deleteowner"],
		)

		if err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct {
		name       string
		entryOwner string
		actor      string
		private    bool
		version    int64
		wantStatus int
	}{
		{
			"owner_deletes_own_shared_entry",
			"deleteowner", "deleteowner",
			false, 1, 204,
		},
		{
			"owner_deletes_own_private_entry",
			"deleteowner", "deleteowner",
			true, 1, 204,
		},
		{
			"owner_deletes_writer_shared_entry",
			"deletewriter", "deleteowner",
			false, 1, 204,
		},
		{
			"owner_cannot_delete_writer_private_entry",
			"deletewriter", "deleteowner",
			true, 1, 404,
		},
		{
			"writer_deletes_own_shared_entry",
			"deletewriter", "deletewriter",
			false, 1, 204,
		},
		{
			"writer_deletes_own_private_entry",
			"deletewriter", "deletewriter",
			true, 1, 204,
		},
		{
			"writer_cannot_delete_owner_shared_entry",
			"deleteowner", "deletewriter",
			false, 1, 403,
		},
		{
			"writer_cannot_delete_owner_private_entry",
			"deleteowner", "deletewriter",
			true, 1, 404,
		},
		{
			"reader_cannot_delete_shared_entry",
			"deleteowner", "deletereader",
			false, 1, 403,
		},
		{
			"reader_cannot_discover_private_entry",
			"deleteowner", "deletereader",
			true, 1, 404,
		},
		{
			"stranger_cannot_delete_entry",
			"deleteowner", "deletestranger",
			false, 1, 404,
		},
		{
			"private_entry_hides_version_conflict",
			"deleteowner", "deletewriter",
			true, 999, 404,
		},
		{
			"forbidden_entry_hides_version_conflict",
			"deleteowner", "deletewriter",
			false, 999, 403,
		},
		{
			"authorized_user_receives_version_conflict",
			"deleteowner", "deleteowner",
			false, 999, 409,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, err := json.Marshal(
				map[string]any{
					"title":       "Authorization fixture",
					"description": "Deletion permission test",
					"occurredAt":  "2026-11-29T12:00:00Z",
					"isPrivate":   tt.private,
				},
			)

			if err != nil {
				t.Fatal(err)
			}

			entry := readCreatedEntry(
				t,
				createEntryRequest(
					router,
					tokens[tt.entryOwner],
					diary.ID,
					string(body),
				),
			)

			recorder := deleteEntryRequest(
				router,
				tokens[tt.actor],
				diary.ID,
				entry.ID,
				tt.version,
			)

			assertLoginStatus(
				t,
				recorder,
				tt.wantStatus,
			)

			state := getEntryDeletionState(
				t, db, entry.ID,
			)

			if tt.wantStatus == http.StatusNoContent {
				if !state.DeletedAt.Valid ||
					state.Version != 2 ||
					state.UpdatedBy != userIDs[tt.actor] {

					t.Error("incorrect deletion state")
				}

				return
			}

			if state.DeletedAt.Valid ||
				state.Version != 1 ||
				state.UpdatedBy != userIDs[tt.entryOwner] {

				t.Error("rejected deletion modified entry")
			}
		})
	}
}

func TestConcurrentEntryDeletes(t *testing.T) {
	db := testutil.NewMySQL(t)

	router, _ := newDiaryTestRouter(t, db)

	username := "concurrentdeleteowner"

	registerLoginTestUser(t, router, username)

	token := readRefreshTestTokens(
		t,
		loginRequest(
			router,
			username,
			loginTestPassword,
		),
	).AccessToken

	diary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			token,
			`{
                "name":"Concurrent Deletion",
                "isPrivate":true
            }`,
		),
	)

	entry := readCreatedEntry(
		t,
		createEntryRequest(
			router,
			token,
			diary.ID,
			`{
                "title":"Concurrent deletion target",
                "description":"Concurrency test",
                "occurredAt":"2026-11-29T12:00:00Z",
                "isPrivate":true
            }`,
		),
	)

	const clients = 10

	type result struct {
		status int
		body   string
	}

	results := make(chan result, clients)
	start := make(chan struct{})

	var wg sync.WaitGroup

	for i := 0; i < clients; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			<-start

			recorder := deleteEntryRequest(
				router,
				token,
				diary.ID,
				entry.ID,
				1,
			)

			results <- result{
				status: recorder.Code,
				body:   recorder.Body.String(),
			}
		}()
	}

	close(start)

	wg.Wait()
	close(results)

	successful := 0
	notFound := 0

	for result := range results {
		switch result.status {
		case http.StatusNoContent:
			successful++

		case http.StatusNotFound:
			notFound++

		default:
			t.Errorf(
				"unexpected status %d: %s",
				result.status,
				result.body,
			)
		}
	}

	if successful != 1 {
		t.Errorf(
			"expected one successful deletion, got %d",
			successful,
		)
	}

	if notFound != clients-1 {
		t.Errorf(
			"expected %d not found responses, got %d",
			clients-1,
			notFound,
		)
	}

	state := getEntryDeletionState(
		t, db, entry.ID,
	)

	if !state.DeletedAt.Valid ||
		state.Version != 2 {

		t.Error("incorrect final deletion state")
	}
}

func TestConcurrentEntryUpdateAndDelete(t *testing.T) {
	db := testutil.NewMySQL(t)

	router, _ := newDiaryTestRouter(t, db)

	username := "mutationraceowner"

	registerLoginTestUser(t, router, username)

	token := readRefreshTestTokens(
		t,
		loginRequest(
			router,
			username,
			loginTestPassword,
		),
	).AccessToken

	diary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			token,
			`{
                "name":"Mutation Race",
                "isPrivate":true
            }`,
		),
	)

	const iterations = 10

	for i := 0; i < iterations; i++ {
		t.Run(
			fmt.Sprintf("iteration_%d", i),
			func(t *testing.T) {

				entry := readCreatedEntry(
					t,
					createEntryRequest(
						router,
						token,
						diary.ID,
						`{
                            "title":"Original",
                            "description":"Mutation race",
                            "occurredAt":"2026-11-29T12:00:00Z",
                            "isPrivate":true
                        }`,
					),
				)

				start := make(chan struct{})

				var wg sync.WaitGroup

				var updateRecorder *httptest.ResponseRecorder
				var deleteRecorder *httptest.ResponseRecorder

				wg.Add(2)

				go func() {
					defer wg.Done()

					<-start

					updateRecorder = updateEntryRequest(
						router,
						token,
						diary.ID,
						entry.ID,
						`{
                            "version":1,
                            "title":"Updated"
                        }`,
					)
				}()

				go func() {
					defer wg.Done()

					<-start

					deleteRecorder = deleteEntryRequest(
						router,
						token,
						diary.ID,
						entry.ID,
						1,
					)
				}()

				close(start)
				wg.Wait()

				state := getEntryDeletionState(
					t, db, entry.ID,
				)

				if state.Version != 2 {
					t.Fatalf(
						"expected final version 2, got %d",
						state.Version,
					)
				}

				switch {
				case updateRecorder.Code == http.StatusOK &&
					deleteRecorder.Code == http.StatusConflict:

					if state.DeletedAt.Valid ||
						state.Title != "Updated" {

						t.Error(
							"incorrect state after update won",
						)
					}

				case updateRecorder.Code == http.StatusNotFound &&
					deleteRecorder.Code == http.StatusNoContent:

					if !state.DeletedAt.Valid ||
						state.Title != "Original" {

						t.Error(
							"incorrect state after deletion won",
						)
					}

				default:
					t.Fatalf(
						"unexpected outcomes: update=%d (%s), "+
							"delete=%d (%s)",
						updateRecorder.Code,
						updateRecorder.Body.String(),
						deleteRecorder.Code,
						deleteRecorder.Body.String(),
					)
				}
			},
		)
	}
}
