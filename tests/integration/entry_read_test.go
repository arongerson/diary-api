//go:build integration

package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"diary-api/internal/modules/diary/dto"
	"diary-api/tests/testutil"
)

func entryReadRequest(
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

func readEntryPage(
	t *testing.T,
	recorder *httptest.ResponseRecorder,
) dto.EntryPageResponse {
	t.Helper()

	assertLoginStatus(
		t,
		recorder,
		http.StatusOK,
	)

	var result struct {
		Data dto.EntryPageResponse `json:"data"`
	}

	if err := json.Unmarshal(
		recorder.Body.Bytes(),
		&result,
	); err != nil {
		t.Fatal(err)
	}

	return result.Data
}

func TestReadEntriesIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	router, manager := newDiaryTestRouter(t, db)

	usernames := []string{
		"readowner",
		"readwriter",
		"readreader",
		"readstranger",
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

	ownerToken := tokens["readowner"]

	diary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			ownerToken,
			`{
                "name":"Entry Read Test",
                "isPrivate":false
            }`,
		),
	)

	otherDiary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			ownerToken,
			`{
                "name":"Other Diary",
                "isPrivate":true
            }`,
		),
	)

	for _, grant := range []struct {
		username   string
		permission string
	}{
		{"readwriter", "READ_WRITE"},
		{"readreader", "READ"},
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
			userIDs["readowner"],
		)

		if err != nil {
			t.Fatal(err)
		}
	}

	entryIDs := make(map[string]int64)

	fixtures := []struct {
		name     string
		username string
		date     string
		private  bool
	}{
		{
			"owner_shared",
			"readowner",
			"2026-11-10T12:00:00Z",
			false,
		},
		{
			"owner_private",
			"readowner",
			"2026-11-11T12:00:00Z",
			true,
		},
		{
			"writer_shared",
			"readwriter",
			"2026-11-12T12:00:00Z",
			false,
		},
		{
			"writer_private",
			"readwriter",
			"2026-11-13T12:00:00Z",
			true,
		},
	}

	for _, fixture := range fixtures {
		body, err := json.Marshal(
			map[string]any{
				"title":       fixture.name,
				"description": "Integration fixture",
				"occurredAt":  fixture.date,
				"isPrivate":   fixture.private,
			},
		)

		if err != nil {
			t.Fatal(err)
		}

		entry := readCreatedEntry(
			t,
			createEntryRequest(
				router,
				tokens[fixture.username],
				diary.ID,
				string(body),
			),
		)

		entryIDs[fixture.name] = entry.ID
	}

	basePath := fmt.Sprintf(
		"/api/v1/diaries/%d/entries",
		diary.ID,
	)

	t.Run("individual_entry_authorization", func(t *testing.T) {
		tests := []struct {
			username string
			entry    string
			status   int
		}{
			{"readowner", "owner_shared", 200},
			{"readowner", "owner_private", 200},
			{"readowner", "writer_shared", 200},
			{"readowner", "writer_private", 404},

			{"readwriter", "owner_shared", 200},
			{"readwriter", "owner_private", 404},
			{"readwriter", "writer_shared", 200},
			{"readwriter", "writer_private", 200},

			{"readreader", "owner_shared", 200},
			{"readreader", "owner_private", 404},
			{"readreader", "writer_shared", 200},
			{"readreader", "writer_private", 404},

			{"readstranger", "owner_shared", 404},
			{"readstranger", "owner_private", 404},
			{"readstranger", "writer_shared", 404},
			{"readstranger", "writer_private", 404},
		}

		for _, tt := range tests {
			t.Run(
				tt.username+"_"+tt.entry,
				func(t *testing.T) {
					path := fmt.Sprintf(
						"%s/%d",
						basePath,
						entryIDs[tt.entry],
					)

					recorder := entryReadRequest(
						router,
						tokens[tt.username],
						path,
					)

					assertLoginStatus(
						t,
						recorder,
						tt.status,
					)

					if tt.status != 200 {
						return
					}

					var result struct {
						Data dto.EntryResponse `json:"data"`
					}

					err := json.Unmarshal(
						recorder.Body.Bytes(),
						&result,
					)

					if err != nil {
						t.Fatal(err)
					}

					if result.Data.ID != entryIDs[tt.entry] ||
						result.Data.DiaryID != diary.ID {
						t.Error("incorrect retrieved entry")
					}
				},
			)
		}
	})

	t.Run("list_visibility_and_order", func(t *testing.T) {
		tests := []struct {
			username string
			expected []string
		}{
			{
				"readowner",
				[]string{
					"writer_shared",
					"owner_private",
					"owner_shared",
				},
			},
			{
				"readwriter",
				[]string{
					"writer_private",
					"writer_shared",
					"owner_shared",
				},
			},
			{
				"readreader",
				[]string{
					"writer_shared",
					"owner_shared",
				},
			},
		}

		for _, tt := range tests {
			t.Run(tt.username, func(t *testing.T) {
				page := readEntryPage(
					t,
					entryReadRequest(
						router,
						tokens[tt.username],
						basePath,
					),
				)

				if page.TotalItems != int64(len(tt.expected)) {
					t.Error("incorrect visible entry count")
				}

				if len(page.Items) != len(tt.expected) {
					t.Fatal("incorrect number of entries")
				}

				for i, expected := range tt.expected {
					if page.Items[i].ID != entryIDs[expected] {
						t.Errorf(
							"unexpected entry at position %d",
							i,
						)
					}
				}
			})
		}
	})

	t.Run("pagination", func(t *testing.T) {
		first := readEntryPage(
			t,
			entryReadRequest(
				router,
				ownerToken,
				basePath+"?page=1&size=2",
			),
		)

		if first.TotalItems != 3 ||
			first.TotalPages != 2 ||
			len(first.Items) != 2 ||
			!first.HasNext {
			t.Fatal("incorrect first page")
		}

		second := readEntryPage(
			t,
			entryReadRequest(
				router,
				ownerToken,
				basePath+"?page=2&size=2",
			),
		)

		if second.TotalItems != 3 ||
			second.TotalPages != 2 ||
			len(second.Items) != 1 ||
			second.HasNext {
			t.Fatal("incorrect second page")
		}

		if second.Items[0].ID != entryIDs["owner_shared"] {
			t.Error("incorrect second-page entry")
		}
	})

	t.Run("date_range", func(t *testing.T) {
		page := readEntryPage(
			t,
			entryReadRequest(
				router,
				ownerToken,
				basePath+
					"?from=2026-11-11T12:00:00Z"+
					"&to=2026-11-12T12:00:00Z",
			),
		)

		if page.TotalItems != 1 ||
			len(page.Items) != 1 {
			t.Fatal("incorrect date filtering")
		}

		if page.Items[0].ID != entryIDs["owner_private"] {
			t.Error("incorrect date-filtered entry")
		}
	})

	t.Run("empty_accessible_diary", func(t *testing.T) {
		path := fmt.Sprintf(
			"/api/v1/diaries/%d/entries",
			otherDiary.ID,
		)

		page := readEntryPage(
			t,
			entryReadRequest(
				router,
				ownerToken,
				path,
			),
		)

		if page.Items == nil ||
			len(page.Items) != 0 ||
			page.TotalItems != 0 ||
			page.TotalPages != 0 ||
			page.HasNext {
			t.Error("incorrect empty diary response")
		}
	})

	t.Run("wrong_parent_diary", func(t *testing.T) {
		path := fmt.Sprintf(
			"/api/v1/diaries/%d/entries/%d",
			otherDiary.ID,
			entryIDs["owner_shared"],
		)

		assertLoginStatus(
			t,
			entryReadRequest(
				router,
				ownerToken,
				path,
			),
			http.StatusNotFound,
		)
	})

	t.Run("stranger_cannot_list", func(t *testing.T) {
		assertLoginStatus(
			t,
			entryReadRequest(
				router,
				tokens["readstranger"],
				basePath,
			),
			http.StatusNotFound,
		)
	})

	t.Run("unauthenticated", func(t *testing.T) {
		assertLoginStatus(
			t,
			entryReadRequest(router, "", basePath),
			http.StatusUnauthorized,
		)
	})

	t.Run("deleted_entry", func(t *testing.T) {
		entryID := entryIDs["owner_shared"]

		_, err := db.ExecContext(
			t.Context(),
			`UPDATE diary_entries
             SET deleted_at = CURRENT_TIMESTAMP(6)
             WHERE id = ?`,
			entryID,
		)

		if err != nil {
			t.Fatal(err)
		}

		path := fmt.Sprintf(
			"%s/%d",
			basePath,
			entryID,
		)

		assertLoginStatus(
			t,
			entryReadRequest(
				router,
				ownerToken,
				path,
			),
			http.StatusNotFound,
		)

		page := readEntryPage(
			t,
			entryReadRequest(
				router,
				ownerToken,
				basePath,
			),
		)

		if page.TotalItems != 2 ||
			len(page.Items) != 2 {
			t.Error("deleted entry included in list")
		}
	})

	t.Run("diary_made_private", func(t *testing.T) {
		_, err := db.ExecContext(
			t.Context(),
			`UPDATE diaries
             SET is_private = TRUE
             WHERE id = ?`,
			diary.ID,
		)

		if err != nil {
			t.Fatal(err)
		}

		assertLoginStatus(
			t,
			entryReadRequest(
				router,
				tokens["readwriter"],
				basePath,
			),
			http.StatusNotFound,
		)

		path := fmt.Sprintf(
			"%s/%d",
			basePath,
			entryIDs["writer_private"],
		)

		assertLoginStatus(
			t,
			entryReadRequest(
				router,
				tokens["readwriter"],
				path,
			),
			http.StatusNotFound,
		)

		page := readEntryPage(
			t,
			entryReadRequest(
				router,
				ownerToken,
				basePath,
			),
		)

		if page.TotalItems != 2 {
			t.Error("incorrect owner visibility")
		}
	})

	t.Run("deleted_parent_diary", func(t *testing.T) {
		_, err := db.ExecContext(
			t.Context(),
			`UPDATE diaries
             SET deleted_at = CURRENT_TIMESTAMP(6)
             WHERE id = ?`,
			diary.ID,
		)

		if err != nil {
			t.Fatal(err)
		}

		assertLoginStatus(
			t,
			entryReadRequest(
				router,
				ownerToken,
				basePath,
			),
			http.StatusNotFound,
		)

		path := fmt.Sprintf(
			"%s/%d",
			basePath,
			entryIDs["owner_private"],
		)

		assertLoginStatus(
			t,
			entryReadRequest(
				router,
				ownerToken,
				path,
			),
			http.StatusNotFound,
		)
	})
}
