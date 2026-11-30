//go:build integration

package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"diary-api/internal/modules/diary/dto"
	"diary-api/tests/testutil"
)

func updateEntryRequest(
	router http.Handler,
	token string,
	diaryID int64,
	entryID int64,
	body string,
) *httptest.ResponseRecorder {

	path := fmt.Sprintf(
		"/api/v1/diaries/%d/entries/%d",
		diaryID,
		entryID,
	)

	req := httptest.NewRequest(
		http.MethodPatch,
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

func readUpdatedEntry(
	t *testing.T,
	recorder *httptest.ResponseRecorder,
) dto.EntryResponse {
	t.Helper()

	assertLoginStatus(
		t,
		recorder,
		http.StatusOK,
	)

	var result struct {
		Data dto.EntryResponse `json:"data"`
	}

	if err := json.Unmarshal(
		recorder.Body.Bytes(),
		&result,
	); err != nil {

		t.Fatal(err)
	}

	return result.Data
}

func TestUpdateEntryIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	router, _ := newDiaryTestRouter(t, db)

	username := "entryupdateowner"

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
                "name":"Entry Update Test",
                "isPrivate":false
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
                "title":"Original title",
                "description":"Original description",
                "occurredAt":"2026-11-29T12:00:00Z",
                "location":{
                    "latitude":40.19,
                    "longitude":-85.38
                },
                "keyValues":{
                    "mood":"Happy"
                },
                "isPrivate":false
            }`,
		),
	)

	if entry.Version != 1 {
		t.Fatal("expected initial version 1")
	}

	t.Run("partial_update", func(t *testing.T) {
		updated := readUpdatedEntry(
			t,
			updateEntryRequest(
				router,
				token,
				diary.ID,
				entry.ID,
				`{
                    "version":1,
                    "title":"Updated title"
                }`,
			),
		)

		if updated.Title != "Updated title" ||
			updated.Description != "Original description" ||
			updated.Version != 2 ||
			updated.OwnerID != entry.OwnerID ||
			updated.DiaryID != entry.DiaryID ||
			updated.IsPrivate != entry.IsPrivate {

			t.Fatal("incorrect partial update")
		}

		if !updated.OccurredAt.Equal(entry.OccurredAt) {
			t.Error("event timestamp changed unexpectedly")
		}

		if !updated.CreatedAt.Equal(entry.CreatedAt) {
			t.Error("creation timestamp changed")
		}

		if updated.Location == nil {
			t.Error("existing location was lost")
		}

		if updated.KeyValues["mood"] != "Happy" {
			t.Error("existing metadata was lost")
		}
	})

	t.Run("stale_version", func(t *testing.T) {
		recorder := updateEntryRequest(
			router,
			token,
			diary.ID,
			entry.ID,
			`{
                "version":1,
                "title":"Stale update"
            }`,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusConflict,
		)

		var title string
		var version int64

		err := db.QueryRowContext(
			t.Context(),
			`SELECT title, version
             FROM diary_entries
             WHERE id = ?`,
			entry.ID,
		).Scan(&title, &version)

		if err != nil {
			t.Fatal(err)
		}

		if title != "Updated title" || version != 2 {
			t.Error("stale request modified database")
		}
	})

	t.Run("clear_location", func(t *testing.T) {
		updated := readUpdatedEntry(
			t,
			updateEntryRequest(
				router,
				token,
				diary.ID,
				entry.ID,
				`{
                    "version":2,
                    "location":null
                }`,
			),
		)

		if updated.Location != nil ||
			updated.Version != 3 {

			t.Error("location was not cleared")
		}

		var latitudeNull bool
		var longitudeNull bool

		err := db.QueryRowContext(
			t.Context(),
			`SELECT
                latitude IS NULL,
                longitude IS NULL
             FROM diary_entries
             WHERE id = ?`,
			entry.ID,
		).Scan(
			&latitudeNull,
			&longitudeNull,
		)

		if err != nil {
			t.Fatal(err)
		}

		if !latitudeNull || !longitudeNull {
			t.Error("coordinates were not cleared in database")
		}
	})

	t.Run("replace_metadata", func(t *testing.T) {
		updated := readUpdatedEntry(
			t,
			updateEntryRequest(
				router,
				token,
				diary.ID,
				entry.ID,
				`{
                    "version":3,
                    "keyValues":{
                        "weather":"Sunny"
                    }
                }`,
			),
		)

		if updated.Version != 4 ||
			len(updated.KeyValues) != 1 ||
			updated.KeyValues["weather"] != "Sunny" {

			t.Error("metadata was not replaced")
		}
	})

	t.Run("clear_metadata_and_description", func(t *testing.T) {
		updated := readUpdatedEntry(
			t,
			updateEntryRequest(
				router,
				token,
				diary.ID,
				entry.ID,
				`{
                    "version":4,
                    "description":"",
                    "keyValues":{}
                }`,
			),
		)

		if updated.Version != 5 ||
			updated.Description != "" ||
			updated.KeyValues == nil ||
			len(updated.KeyValues) != 0 {

			t.Error("fields were not cleared")
		}
	})

	t.Run("change_privacy", func(t *testing.T) {
		updated := readUpdatedEntry(
			t,
			updateEntryRequest(
				router,
				token,
				diary.ID,
				entry.ID,
				`{
                    "version":5,
                    "isPrivate":true
                }`,
			),
		)

		if !updated.IsPrivate ||
			updated.Version != 6 {

			t.Error("privacy was not updated")
		}
	})

	t.Run("no_changes", func(t *testing.T) {
		assertLoginStatus(
			t,
			updateEntryRequest(
				router,
				token,
				diary.ID,
				entry.ID,
				`{"version":6}`,
			),
			http.StatusBadRequest,
		)
	})

	t.Run("missing_authentication", func(t *testing.T) {
		assertLoginStatus(
			t,
			updateEntryRequest(
				router,
				"",
				diary.ID,
				entry.ID,
				`{"version":6,"title":"Invalid"}`,
			),
			http.StatusUnauthorized,
		)
	})

	t.Run("verify_final_database_state", func(t *testing.T) {
		var version int64
		var title string
		var private bool
		var updatedBy int64

		err := db.QueryRowContext(
			t.Context(),
			`SELECT
                version,
                title,
                is_private,
                updated_by
             FROM diary_entries
             WHERE id = ?`,
			entry.ID,
		).Scan(
			&version,
			&title,
			&private,
			&updatedBy,
		)

		if err != nil {
			t.Fatal(err)
		}

		if version != 6 ||
			title != "Updated title" ||
			!private ||
			updatedBy != entry.OwnerID {

			t.Error("incorrect final database state")
		}
	})
}

func TestEntryUpdateAuthorization(t *testing.T) {
	db := testutil.NewMySQL(t)

	router, manager := newDiaryTestRouter(t, db)

	usernames := []string{
		"updateowner",
		"updatewriter",
		"updatereader",
		"updatestranger",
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

		identity, err := manager.ValidateAccessToken(token)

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
			tokens["updateowner"],
			`{
                "name":"Authorization Test",
                "isPrivate":false
            }`,
		),
	)

	for _, grant := range []struct {
		username   string
		permission string
	}{
		{"updatewriter", "READ_WRITE"},
		{"updatereader", "READ"},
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
			userIDs["updateowner"],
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
		body       string
		wantStatus int
	}{
		{
			"owner_updates_own_entry",
			"updateowner", "updateowner",
			false,
			`{"version":1,"title":"Updated"}`,
			200,
		},
		{
			"writer_updates_shared_entry",
			"updateowner", "updatewriter",
			false,
			`{"version":1,"title":"Updated"}`,
			200,
		},
		{
			"writer_updates_own_private_entry",
			"updatewriter", "updatewriter",
			true,
			`{"version":1,"title":"Updated"}`,
			200,
		},
		{
			"owner_updates_writer_shared_entry",
			"updatewriter", "updateowner",
			false,
			`{"version":1,"title":"Updated"}`,
			200,
		},
		{
			"reader_cannot_update",
			"updateowner", "updatereader",
			false,
			`{"version":1,"title":"Updated"}`,
			403,
		},
		{
			"stranger_cannot_update",
			"updateowner", "updatestranger",
			false,
			`{"version":1,"title":"Updated"}`,
			404,
		},
		{
			"writer_cannot_update_owner_private_entry",
			"updateowner", "updatewriter",
			true,
			`{"version":1,"title":"Updated"}`,
			404,
		},
		{
			"owner_cannot_update_writer_private_entry",
			"updatewriter", "updateowner",
			true,
			`{"version":1,"title":"Updated"}`,
			404,
		},
		{
			"reader_cannot_discover_private_entry",
			"updateowner", "updatereader",
			true,
			`{"version":1,"title":"Updated"}`,
			404,
		},
		{
			"writer_cannot_change_owner_privacy",
			"updateowner", "updatewriter",
			false,
			`{"version":1,"isPrivate":true}`,
			403,
		},
		{
			"owner_cannot_change_writer_privacy",
			"updatewriter", "updateowner",
			false,
			`{"version":1,"isPrivate":true}`,
			403,
		},
		{
			"writer_can_change_own_privacy",
			"updatewriter", "updatewriter",
			false,
			`{"version":1,"isPrivate":true}`,
			200,
		},
		{
			"private_entry_hides_version_conflict",
			"updateowner", "updatewriter",
			true,
			`{"version":999,"title":"Updated"}`,
			404,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, err := json.Marshal(
				map[string]any{
					"title":       "Original",
					"description": "Authorization fixture",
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

			recorder := updateEntryRequest(
				router,
				tokens[tt.actor],
				diary.ID,
				entry.ID,
				tt.body,
			)

			assertLoginStatus(
				t,
				recorder,
				tt.wantStatus,
			)

			var version int64
			var updatedBy int64
			var ownerID int64
			var title string
			var private bool

			err = db.QueryRowContext(
				t.Context(),
				`SELECT
                    version,
                    updated_by,
                    owner_id,
                    title,
                    is_private
                 FROM diary_entries
                 WHERE id = ?`,
				entry.ID,
			).Scan(
				&version,
				&updatedBy,
				&ownerID,
				&title,
				&private,
			)

			if err != nil {
				t.Fatal(err)
			}

			if ownerID != userIDs[tt.entryOwner] {
				t.Error("entry ownership changed")
			}

			if tt.wantStatus == http.StatusOK {
				if version != 2 ||
					updatedBy != userIDs[tt.actor] {

					t.Error("incorrect update audit fields")
				}

				return
			}

			if version != 1 ||
				title != "Original" ||
				private != tt.private ||
				updatedBy != userIDs[tt.entryOwner] {

				t.Error("rejected update modified entry")
			}
		})
	}
}

func TestConcurrentEntryUpdates(t *testing.T) {
	db := testutil.NewMySQL(t)

	router, _ := newDiaryTestRouter(t, db)

	username := "concurrententryowner"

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
                "name":"Concurrent Updates",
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
                "title":"Original",
                "description":"Concurrency test",
                "occurredAt":"2026-11-29T12:00:00Z",
                "isPrivate":true
            }`,
		),
	)

	const clients = 10

	type updateResult struct {
		status int
		title  string
		body   string
	}

	results := make(chan updateResult, clients)
	start := make(chan struct{})

	var wg sync.WaitGroup

	for i := 0; i < clients; i++ {
		wg.Add(1)

		go func(clientID int) {
			defer wg.Done()

			<-start

			title := fmt.Sprintf(
				"Updated by client %d",
				clientID,
			)

			body := fmt.Sprintf(
				`{"version":1,"title":%q}`,
				title,
			)

			recorder := updateEntryRequest(
				router,
				token,
				diary.ID,
				entry.ID,
				body,
			)

			results <- updateResult{
				status: recorder.Code,
				title:  title,
				body:   recorder.Body.String(),
			}
		}(i)
	}

	close(start)

	wg.Wait()
	close(results)

	successful := 0
	conflicts := 0
	winningTitle := ""

	for result := range results {
		switch result.status {
		case http.StatusOK:
			successful++
			winningTitle = result.title

		case http.StatusConflict:
			conflicts++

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
			"expected 1 successful update, got %d",
			successful,
		)
	}

	if conflicts != clients-1 {
		t.Errorf(
			"expected %d conflicts, got %d",
			clients-1,
			conflicts,
		)
	}

	var finalVersion int64
	var finalTitle string

	err := db.QueryRowContext(
		t.Context(),
		`SELECT version, title
         FROM diary_entries
         WHERE id = ?`,
		entry.ID,
	).Scan(
		&finalVersion,
		&finalTitle,
	)

	if err != nil {
		t.Fatal(err)
	}

	if finalVersion != 2 {
		t.Errorf(
			"expected final version 2, got %d",
			finalVersion,
		)
	}

	if finalTitle != winningTitle {
		t.Errorf(
			"expected winning title %q, got %q",
			winningTitle,
			finalTitle,
		)
	}
}
