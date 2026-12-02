//go:build integration

package integration

import (
	"database/sql"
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

func grantAccessRequest(
	router http.Handler,
	token string,
	diaryID int64,
	body string,
) *httptest.ResponseRecorder {

	path := fmt.Sprintf(
		"/api/v1/diaries/%d/access",
		diaryID,
	)

	req := httptest.NewRequest(
		http.MethodPost,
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

func grantAccessBody(
	userID int64,
	permission string,
) string {
	return fmt.Sprintf(
		`{"userId":%d,"permission":%q}`,
		userID,
		permission,
	)
}

func readGrantedAccess(
	t *testing.T,
	recorder *httptest.ResponseRecorder,
) dto.DiaryAccessResponse {

	t.Helper()

	assertLoginStatus(
		t,
		recorder,
		http.StatusCreated,
	)

	var body struct {
		Data dto.DiaryAccessResponse `json:"data"`
	}

	if err := json.Unmarshal(
		recorder.Body.Bytes(),
		&body,
	); err != nil {
		t.Fatal(err)
	}

	return body.Data
}

func assertAccessGrantError(
	t *testing.T,
	recorder *httptest.ResponseRecorder,
	status int,
	code string,
) {
	t.Helper()

	assertLoginStatus(t, recorder, status)

	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}

	if err := json.Unmarshal(
		recorder.Body.Bytes(),
		&body,
	); err != nil {
		t.Fatal(err)
	}

	if body.Error.Code != code {
		t.Fatalf(
			"expected error code %s, got %s",
			code,
			body.Error.Code,
		)
	}
}

func countAccessGrants(
	t *testing.T,
	db *sql.DB,
	diaryID int64,
) int {
	t.Helper()

	var count int

	err := db.QueryRowContext(
		t.Context(),
		`SELECT COUNT(*)
         FROM diary_access
         WHERE diary_id = ?`,
		diaryID,
	).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}

	return count
}

type accessTestUser struct {
	ID    int64
	Token string
}

func TestGrantAccessIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	router, manager := newDiaryTestRouter(t, db)

	users := make(map[string]accessTestUser)

	usernames := []string{
		"grantowner",
		"grantreader",
		"grantwriter",
		"grantstranger",
		"grantdeleted",
	}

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

		identity, err := manager.ValidateAccessToken(
			token,
		)

		if err != nil {
			t.Fatal(err)
		}

		users[username] = accessTestUser{
			ID:    identity.UserID,
			Token: token,
		}
	}

	owner := users["grantowner"]
	reader := users["grantreader"]
	writer := users["grantwriter"]
	stranger := users["grantstranger"]
	deletedUser := users["grantdeleted"]

	diary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			owner.Token,
			`{
                "name":"Sharing Test",
                "isPrivate":false
            }`,
		),
	)

	privateDiary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			owner.Token,
			`{
                "name":"Private Diary",
                "isPrivate":true
            }`,
		),
	)

	deletedDiary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			owner.Token,
			`{
                "name":"Deleted Diary",
                "isPrivate":false
            }`,
		),
	)

	_, err := db.ExecContext(
		t.Context(),
		`UPDATE diaries
         SET deleted_at = CURRENT_TIMESTAMP(6)
         WHERE id = ?`,
		deletedDiary.ID,
	)

	if err != nil {
		t.Fatal(err)
	}

	_, err = db.ExecContext(
		t.Context(),
		`UPDATE users
         SET deleted_at = CURRENT_TIMESTAMP(6)
         WHERE id = ?`,
		deletedUser.ID,
	)

	if err != nil {
		t.Fatal(err)
	}

	t.Run("grant_read_access", func(t *testing.T) {
		access := readGrantedAccess(
			t,
			grantAccessRequest(
				router,
				owner.Token,
				diary.ID,
				grantAccessBody(
					reader.ID,
					"READ",
				),
			),
		)

		if access.DiaryID != diary.ID ||
			access.UserID != reader.ID ||
			access.GrantedBy != owner.ID ||
			access.Permission != "READ" ||
			access.CreatedAt.IsZero() ||
			access.UpdatedAt.IsZero() {

			t.Error("incorrect READ access response")
		}
	})

	t.Run("grant_read_write_access", func(t *testing.T) {
		access := readGrantedAccess(
			t,
			grantAccessRequest(
				router,
				owner.Token,
				diary.ID,
				grantAccessBody(
					writer.ID,
					"READ_WRITE",
				),
			),
		)

		if access.DiaryID != diary.ID ||
			access.UserID != writer.ID ||
			access.GrantedBy != owner.ID ||
			access.Permission != "READ_WRITE" {

			t.Error("incorrect READ_WRITE access")
		}
	})

	t.Run("verify_persisted_grants", func(t *testing.T) {
		for _, expected := range []struct {
			userID     int64
			permission string
		}{
			{reader.ID, "READ"},
			{writer.ID, "READ_WRITE"},
		} {
			var permission string
			var grantedBy int64

			err := db.QueryRowContext(
				t.Context(),
				`SELECT permission, granted_by
                 FROM diary_access
                 WHERE diary_id = ?
                   AND user_id = ?`,
				diary.ID,
				expected.userID,
			).Scan(
				&permission,
				&grantedBy,
			)

			if err != nil {
				t.Fatal(err)
			}

			if permission != expected.permission ||
				grantedBy != owner.ID {

				t.Error("incorrect persisted grant")
			}
		}
	})

	t.Run("reader_can_retrieve_diary", func(t *testing.T) {
		recorder := diaryByIDRequest(
			router,
			reader.Token,
			diary.ID,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusOK,
		)
	})

	t.Run("writer_can_retrieve_diary", func(t *testing.T) {
		recorder := diaryByIDRequest(
			router,
			writer.Token,
			diary.ID,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusOK,
		)
	})

	t.Run("shared_diary_appears_in_list", func(t *testing.T) {
		page := readDiaryList(
			t,
			listDiariesRequest(
				router,
				reader.Token,
				"",
			),
		)

		assertDiaryIDs(
			t,
			page.Items,
			diary.ID,
		)
	})

	tests := []struct {
		name       string
		token      string
		diaryID    int64
		body       string
		wantStatus int
		wantCode   string
	}{
		{
			"duplicate_same_permission",
			owner.Token,
			diary.ID,
			grantAccessBody(reader.ID, "READ"),
			409,
			"DIARY_ACCESS_EXISTS",
		},
		{
			"duplicate_different_permission",
			owner.Token,
			diary.ID,
			grantAccessBody(reader.ID, "READ_WRITE"),
			409,
			"DIARY_ACCESS_EXISTS",
		},
		{
			"reader_cannot_grant_access",
			reader.Token,
			diary.ID,
			grantAccessBody(stranger.ID, "READ"),
			403,
			"ACCESS_MANAGEMENT_FORBIDDEN",
		},
		{
			"writer_cannot_grant_access",
			writer.Token,
			diary.ID,
			grantAccessBody(stranger.ID, "READ"),
			403,
			"ACCESS_MANAGEMENT_FORBIDDEN",
		},
		{
			"stranger_cannot_grant_access",
			stranger.Token,
			diary.ID,
			grantAccessBody(reader.ID, "READ"),
			404,
			"DIARY_NOT_FOUND",
		},
		{
			"private_diary",
			owner.Token,
			privateDiary.ID,
			grantAccessBody(stranger.ID, "READ"),
			409,
			"DIARY_IS_PRIVATE",
		},
		{
			"private_diary_hidden_from_stranger",
			stranger.Token,
			privateDiary.ID,
			grantAccessBody(reader.ID, "READ"),
			404,
			"DIARY_NOT_FOUND",
		},
		{
			"deleted_diary",
			owner.Token,
			deletedDiary.ID,
			grantAccessBody(stranger.ID, "READ"),
			404,
			"DIARY_NOT_FOUND",
		},
		{
			"nonexistent_diary",
			owner.Token,
			9223372036854775807,
			grantAccessBody(stranger.ID, "READ"),
			404,
			"DIARY_NOT_FOUND",
		},
		{
			"nonexistent_target",
			owner.Token,
			diary.ID,
			grantAccessBody(
				9223372036854775807,
				"READ",
			),
			404,
			"TARGET_USER_NOT_FOUND",
		},
		{
			"deleted_target",
			owner.Token,
			diary.ID,
			grantAccessBody(deletedUser.ID, "READ"),
			404,
			"TARGET_USER_NOT_FOUND",
		},
		{
			"self_grant",
			owner.Token,
			diary.ID,
			grantAccessBody(owner.ID, "READ"),
			400,
			"SELF_ACCESS_GRANT",
		},
		{
			"invalid_permission",
			owner.Token,
			diary.ID,
			grantAccessBody(stranger.ID, "ADMIN"),
			400,
			"VALIDATION_ERROR",
		},
		{
			"missing_permission",
			owner.Token,
			diary.ID,
			fmt.Sprintf(
				`{"userId":%d}`,
				stranger.ID,
			),
			400,
			"VALIDATION_ERROR",
		},
		{
			"missing_target",
			owner.Token,
			diary.ID,
			`{"permission":"READ"}`,
			400,
			"VALIDATION_ERROR",
		},
		{
			"unauthenticated",
			"",
			diary.ID,
			grantAccessBody(stranger.ID, "READ"),
			401,
			"UNAUTHORIZED",
		},
		{
			"invalid_token",
			"invalid-token",
			diary.ID,
			grantAccessBody(stranger.ID, "READ"),
			401,
			"UNAUTHORIZED",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := countAccessGrants(
				t,
				db,
				tt.diaryID,
			)

			recorder := grantAccessRequest(
				router,
				tt.token,
				tt.diaryID,
				tt.body,
			)

			// Authentication errors are generated
			// by the existing identity middleware.

			if tt.wantStatus ==
				http.StatusUnauthorized {

				assertLoginStatus(
					t,
					recorder,
					tt.wantStatus,
				)
			} else {
				assertAccessGrantError(
					t,
					recorder,
					tt.wantStatus,
					tt.wantCode,
				)
			}

			after := countAccessGrants(
				t,
				db,
				tt.diaryID,
			)

			if after != before {
				t.Error(
					"rejected grant modified access count",
				)
			}
		})
	}

	t.Run("duplicate_did_not_change_permission", func(t *testing.T) {
		var permission string

		err := db.QueryRowContext(
			t.Context(),
			`SELECT permission
             FROM diary_access
             WHERE diary_id = ?
               AND user_id = ?`,
			diary.ID,
			reader.ID,
		).Scan(&permission)

		if err != nil {
			t.Fatal(err)
		}

		if permission != "READ" {
			t.Error("duplicate grant changed permission")
		}
	})

	t.Run("stranger_still_has_no_access", func(t *testing.T) {
		recorder := diaryByIDRequest(
			router,
			stranger.Token,
			diary.ID,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusNotFound,
		)
	})

	t.Run("final_access_count", func(t *testing.T) {
		count := countAccessGrants(
			t,
			db,
			diary.ID,
		)

		if count != 2 {
			t.Errorf(
				"expected two grants, got %d",
				count,
			)
		}
	})
}

func TestGrantedAccessEntryPermissions(t *testing.T) {
	db := testutil.NewMySQL(t)

	router, manager := newDiaryTestRouter(t, db)

	users := make(map[string]accessTestUser)

	for _, username := range []string{
		"entrygrantowner",
		"entrygrantreader",
		"entrygrantwriter",
	} {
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

		identity, err := manager.ValidateAccessToken(
			token,
		)

		if err != nil {
			t.Fatal(err)
		}

		users[username] = accessTestUser{
			ID:    identity.UserID,
			Token: token,
		}
	}

	owner := users["entrygrantowner"]
	reader := users["entrygrantreader"]
	writer := users["entrygrantwriter"]

	diary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			owner.Token,
			`{
                "name":"Entry Permission Test",
                "isPrivate":false
            }`,
		),
	)

	publicEntry := readCreatedEntry(
		t,
		createEntryRequest(
			router,
			owner.Token,
			diary.ID,
			`{
                "title":"Shared entry",
                "description":"Visible to collaborators",
                "occurredAt":"2026-11-30T12:00:00Z",
                "isPrivate":false
            }`,
		),
	)

	privateEntry := readCreatedEntry(
		t,
		createEntryRequest(
			router,
			owner.Token,
			diary.ID,
			`{
                "title":"Private entry",
                "description":"Visible only to the owner",
                "occurredAt":"2026-11-30T12:00:00Z",
                "isPrivate":true
            }`,
		),
	)

	readGrantedAccess(
		t,
		grantAccessRequest(
			router,
			owner.Token,
			diary.ID,
			grantAccessBody(reader.ID, "READ"),
		),
	)

	readGrantedAccess(
		t,
		grantAccessRequest(
			router,
			owner.Token,
			diary.ID,
			grantAccessBody(writer.ID, "READ_WRITE"),
		),
	)

	sharedPath := fmt.Sprintf(
		"/api/v1/diaries/%d/entries/%d",
		diary.ID,
		publicEntry.ID,
	)

	privatePath := fmt.Sprintf(
		"/api/v1/diaries/%d/entries/%d",
		diary.ID,
		privateEntry.ID,
	)

	const entryBody = `{
        "title":"Collaborator entry",
        "description":"Created by collaborator",
        "occurredAt":"2026-11-30T13:00:00Z",
        "isPrivate":false
    }`

	t.Run("reader_can_view_shared_entry", func(t *testing.T) {
		recorder := entryDeleteGetRequest(
			router,
			reader.Token,
			sharedPath,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusOK,
		)
	})

	t.Run("reader_cannot_view_private_entry", func(t *testing.T) {
		recorder := entryDeleteGetRequest(
			router,
			reader.Token,
			privatePath,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusNotFound,
		)
	})

	t.Run("writer_cannot_view_private_entry", func(t *testing.T) {
		recorder := entryDeleteGetRequest(
			router,
			writer.Token,
			privatePath,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusNotFound,
		)
	})

	t.Run("reader_cannot_create_entry", func(t *testing.T) {

		recorder := createEntryRequest(
			router,
			reader.Token,
			diary.ID,
			entryBody,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusForbidden,
		)
	})

	t.Run("reader_cannot_update_entry", func(t *testing.T) {
		recorder := updateEntryRequest(
			router,
			reader.Token,
			diary.ID,
			publicEntry.ID,
			`{
                "version":1,
                "title":"Unauthorized update"
            }`,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusForbidden,
		)
	})

	t.Run("writer_can_create_entry", func(t *testing.T) {
		entry := readCreatedEntry(
			t,
			createEntryRequest(
				router,
				writer.Token,
				diary.ID,
				entryBody,
			),
		)

		if entry.OwnerID != writer.ID {
			t.Error("incorrect entry owner")
		}
	})

	t.Run("writer_can_update_shared_entry", func(t *testing.T) {
		recorder := updateEntryRequest(
			router,
			writer.Token,
			diary.ID,
			publicEntry.ID,
			`{
                "version":1,
                "title":"Updated by collaborator"
            }`,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusOK,
		)

		state := getEntryDeletionState(
			t,
			db,
			publicEntry.ID,
		)

		if state.Version != 2 ||
			state.UpdatedBy != writer.ID ||
			state.Title != "Updated by collaborator" {

			t.Error("incorrect collaborator update")
		}
	})

	t.Run("writer_cannot_delete_owner_entry", func(t *testing.T) {
		recorder := deleteEntryRequest(
			router,
			writer.Token,
			diary.ID,
			publicEntry.ID,
			2,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusForbidden,
		)
	})

	t.Run("writer_can_delete_own_entry", func(t *testing.T) {
		entry := readCreatedEntry(
			t,
			createEntryRequest(
				router,
				writer.Token,
				diary.ID,
				entryBody,
			),
		)

		recorder := deleteEntryRequest(
			router,
			writer.Token,
			diary.ID,
			entry.ID,
			1,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusNoContent,
		)
	})

	t.Run("private_entry_unchanged", func(t *testing.T) {
		state := getEntryDeletionState(
			t,
			db,
			privateEntry.ID,
		)

		if state.DeletedAt.Valid ||
			state.Version != 1 ||
			state.UpdatedBy != owner.ID {

			t.Error("private entry was modified")
		}
	})
}

func TestConcurrentAccessGrants(t *testing.T) {
	db := testutil.NewMySQL(t)

	router, manager := newDiaryTestRouter(t, db)

	registerLoginTestUser(
		t,
		router,
		"concurrentgrantowner",
	)

	registerLoginTestUser(
		t,
		router,
		"concurrentgranttarget",
	)

	ownerToken := readRefreshTestTokens(
		t,
		loginRequest(
			router,
			"concurrentgrantowner",
			loginTestPassword,
		),
	).AccessToken

	targetToken := readRefreshTestTokens(
		t,
		loginRequest(
			router,
			"concurrentgranttarget",
			loginTestPassword,
		),
	).AccessToken

	targetIdentity, err :=
		manager.ValidateAccessToken(targetToken)

	if err != nil {
		t.Fatal(err)
	}

	diary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			ownerToken,
			`{
                "name":"Concurrent Grant Test",
                "isPrivate":false
            }`,
		),
	)

	const clients = 10

	type result struct {
		status     int
		permission string
		body       string
	}

	results := make(chan result, clients)

	start := make(chan struct{})

	var wg sync.WaitGroup

	for i := 0; i < clients; i++ {
		permission := "READ"

		if i%2 == 1 {
			permission = "READ_WRITE"
		}

		wg.Add(1)

		go func(permission string) {
			defer wg.Done()

			<-start

			recorder := grantAccessRequest(
				router,
				ownerToken,
				diary.ID,
				grantAccessBody(
					targetIdentity.UserID,
					permission,
				),
			)

			results <- result{
				status:     recorder.Code,
				permission: permission,
				body:       recorder.Body.String(),
			}
		}(permission)
	}

	close(start)

	wg.Wait()
	close(results)

	successful := 0
	conflicts := 0

	var winningPermission string

	for result := range results {
		switch result.status {
		case http.StatusCreated:
			successful++
			winningPermission = result.permission

		case http.StatusConflict:
			conflicts++

			var body struct {
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
			}

			if err := json.Unmarshal(
				[]byte(result.body),
				&body,
			); err != nil {
				t.Error(err)
				continue
			}

			if body.Error.Code != "DIARY_ACCESS_EXISTS" {
				t.Errorf(
					"unexpected conflict code: %s",
					body.Error.Code,
				)
			}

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
			"expected one successful grant, got %d",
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

	count := countAccessGrants(
		t,
		db,
		diary.ID,
	)

	if count != 1 {
		t.Errorf(
			"expected one access record, got %d",
			count,
		)
	}

	var persistedPermission string

	err = db.QueryRowContext(
		t.Context(),
		`SELECT permission
         FROM diary_access
         WHERE diary_id = ?
           AND user_id = ?`,
		diary.ID,
		targetIdentity.UserID,
	).Scan(&persistedPermission)

	if err != nil {
		t.Fatal(err)
	}

	if persistedPermission != winningPermission {
		t.Errorf(
			"winning permission %s was replaced by %s",
			winningPermission,
			persistedPermission,
		)
	}
}
