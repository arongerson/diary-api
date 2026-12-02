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

func revokeAccessRequest(
	router http.Handler,
	token string,
	diaryID int64,
	targetUserID int64,
) *httptest.ResponseRecorder {

	path := fmt.Sprintf(
		"/api/v1/diaries/%d/access/%d",
		diaryID,
		targetUserID,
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

func assertAccessRevoked(
	t *testing.T,
	recorder *httptest.ResponseRecorder,
) {

	t.Helper()

	assertLoginStatus(
		t,
		recorder,
		http.StatusNoContent,
	)

	if recorder.Body.Len() != 0 {
		t.Fatal("204 response must have an empty body")
	}
}

func assertDiaryGrantCount(
	t *testing.T,
	db *sql.DB,
	diaryID int64,
	userID int64,
	expected int,
) {

	t.Helper()

	var count int

	err := db.QueryRowContext(
		t.Context(),
		`SELECT COUNT(*)
         FROM diary_access
         WHERE diary_id = ?
           AND user_id = ?`,
		diaryID,
		userID,
	).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}

	if count != expected {
		t.Fatalf(
			"expected %d grants, got %d",
			expected,
			count,
		)
	}
}

func TestRevokeAccessIntegration(t *testing.T) {

	db := testutil.NewMySQL(t)

	router, manager := newDiaryTestRouter(t, db)

	users := make(map[string]accessTestUser)

	for _, username := range []string{
		"revokeowner",
		"revokereader",
		"revokewriter",
		"revokestranger",
	} {

		registerLoginTestUser(t, router, username)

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

		users[username] = accessTestUser{
			ID:    identity.UserID,
			Token: token,
		}
	}

	owner := users["revokeowner"]
	reader := users["revokereader"]
	writer := users["revokewriter"]
	stranger := users["revokestranger"]

	diary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			owner.Token,
			`{
                "name":"Access Revocation Test",
                "isPrivate":false
            }`,
		),
	)

	grant := func(
		userID int64,
		permission string,
	) {

		t.Helper()

		readGrantedAccess(
			t,
			grantAccessRequest(
				router,
				owner.Token,
				diary.ID,
				grantAccessBody(userID, permission),
			),
		)
	}

	revoke := func(
		token string,
		userID int64,
	) *httptest.ResponseRecorder {

		return revokeAccessRequest(
			router,
			token,
			diary.ID,
			userID,
		)
	}

	grant(reader.ID, "READ")
	grant(writer.ID, "READ_WRITE")

	errorTests := []struct {
		name       string
		token      string
		targetID   int64
		wantStatus int
		wantCode   string
	}{
		{
			"reader_cannot_revoke_own_access",
			reader.Token,
			reader.ID,
			403,
			"ACCESS_MANAGEMENT_FORBIDDEN",
		},
		{
			"writer_cannot_revoke_own_access",
			writer.Token,
			writer.ID,
			403,
			"ACCESS_MANAGEMENT_FORBIDDEN",
		},
		{
			"writer_cannot_revoke_other_access",
			writer.Token,
			reader.ID,
			403,
			"ACCESS_MANAGEMENT_FORBIDDEN",
		},
		{
			"stranger_cannot_revoke_access",
			stranger.Token,
			reader.ID,
			404,
			"DIARY_NOT_FOUND",
		},
		{
			"cannot_revoke_owner",
			owner.Token,
			owner.ID,
			400,
			"CANNOT_REVOKE_OWNER_ACCESS",
		},
		{
			"missing_grant",
			owner.Token,
			stranger.ID,
			404,
			"ACCESS_GRANT_NOT_FOUND",
		},
		{
			"nonexistent_user",
			owner.Token,
			9223372036854775807,
			404,
			"ACCESS_GRANT_NOT_FOUND",
		},
		{
			"invalid_target",
			owner.Token,
			0,
			400,
			"INVALID_USER_ID",
		},
		{
			"unauthenticated",
			"",
			reader.ID,
			401,
			"UNAUTHORIZED",
		},
		{
			"invalid_token",
			"invalid-token",
			reader.ID,
			401,
			"UNAUTHORIZED",
		},
	}

	for _, tt := range errorTests {

		t.Run(tt.name, func(t *testing.T) {

			recorder := revoke(
				tt.token,
				tt.targetID,
			)

			if tt.wantStatus ==
				http.StatusUnauthorized {

				assertLoginStatus(
					t,
					recorder,
					tt.wantStatus,
				)

				return
			}

			assertAccessGrantError(
				t,
				recorder,
				tt.wantStatus,
				tt.wantCode,
			)
		})
	}

	t.Run("failed_requests_preserve_grants", func(t *testing.T) {

		assertDiaryGrantCount(
			t, db, diary.ID, reader.ID, 1,
		)

		assertDiaryGrantCount(
			t, db, diary.ID, writer.ID, 1,
		)
	})

	t.Run("owner_revokes_read_access", func(t *testing.T) {

		assertAccessRevoked(
			t,
			revoke(owner.Token, reader.ID),
		)

		assertDiaryGrantCount(
			t, db, diary.ID, reader.ID, 0,
		)
	})

	t.Run("other_collaborator_unaffected", func(t *testing.T) {

		assertDiaryGrantCount(
			t, db, diary.ID, writer.ID, 1,
		)

		assertLoginStatus(
			t,
			diaryByIDRequest(
				router,
				writer.Token,
				diary.ID,
			),
			http.StatusOK,
		)
	})

	t.Run("revoked_user_removed_from_list", func(t *testing.T) {

		page := readCollaboratorList(
			t,
			listCollaboratorsRequest(
				router,
				owner.Token,
				diary.ID,
				"",
			),
		)

		if len(page.Items) != 1 {
			t.Fatal("expected one collaborator")
		}

		if page.Items[0].UserID != writer.ID {
			t.Error("incorrect remaining collaborator")
		}
	})

	t.Run("repeated_revocation", func(t *testing.T) {

		assertAccessGrantError(
			t,
			revoke(owner.Token, reader.ID),
			http.StatusNotFound,
			"ACCESS_GRANT_NOT_FOUND",
		)
	})

	t.Run("revoked_user_cannot_manage_access", func(t *testing.T) {

		assertAccessGrantError(
			t,
			revoke(reader.Token, writer.ID),
			http.StatusNotFound,
			"DIARY_NOT_FOUND",
		)
	})

	t.Run("owner_can_regrant_access", func(t *testing.T) {

		grant(reader.ID, "READ_WRITE")

		assertDiaryGrantCount(
			t, db, diary.ID, reader.ID, 1,
		)

		assertLoginStatus(
			t,
			diaryByIDRequest(
				router,
				reader.Token,
				diary.ID,
			),
			http.StatusOK,
		)
	})

	t.Run("owner_revokes_read_write_access", func(t *testing.T) {

		assertAccessRevoked(
			t,
			revoke(owner.Token, reader.ID),
		)

		assertDiaryGrantCount(
			t, db, diary.ID, reader.ID, 0,
		)
	})

	t.Run("revoke_dormant_grant", func(t *testing.T) {

		grant(reader.ID, "READ")

		assertLoginStatus(
			t,
			mutateDiaryRequest(
				router,
				http.MethodPatch,
				owner.Token,
				diary.ID,
				`{"isPrivate":true}`,
			),
			http.StatusOK,
		)

		assertAccessRevoked(
			t,
			revoke(owner.Token, reader.ID),
		)

		assertDiaryGrantCount(
			t, db, diary.ID, reader.ID, 0,
		)
	})

	t.Run("restoring_sharing_does_not_restore_revoked_grant", func(t *testing.T) {

		assertLoginStatus(
			t,
			mutateDiaryRequest(
				router,
				http.MethodPatch,
				owner.Token,
				diary.ID,
				`{"isPrivate":false}`,
			),
			http.StatusOK,
		)

		assertLoginStatus(
			t,
			diaryByIDRequest(
				router,
				reader.Token,
				diary.ID,
			),
			http.StatusNotFound,
		)

		// The writer's dormant grant was not revoked.

		assertLoginStatus(
			t,
			diaryByIDRequest(
				router,
				writer.Token,
				diary.ID,
			),
			http.StatusOK,
		)
	})

	t.Run("revoke_deleted_users_grant", func(t *testing.T) {

		_, err := db.ExecContext(
			t.Context(),
			`UPDATE users
             SET deleted_at = CURRENT_TIMESTAMP(6)
             WHERE id = ?`,
			writer.ID,
		)

		if err != nil {
			t.Fatal(err)
		}

		assertAccessRevoked(
			t,
			revoke(owner.Token, writer.ID),
		)

		assertDiaryGrantCount(
			t, db, diary.ID, writer.ID, 0,
		)
	})

	t.Run("empty_collaborator_list", func(t *testing.T) {

		page := readCollaboratorList(
			t,
			listCollaboratorsRequest(
				router,
				owner.Token,
				diary.ID,
				"",
			),
		)

		if page.Items == nil {
			t.Fatal("items must not be null")
		}

		if len(page.Items) != 0 {
			t.Fatal("expected no collaborators")
		}
	})

	t.Run("nonexistent_diary", func(t *testing.T) {

		assertAccessGrantError(
			t,
			revokeAccessRequest(
				router,
				owner.Token,
				9223372036854775807,
				reader.ID,
			),
			http.StatusNotFound,
			"DIARY_NOT_FOUND",
		)
	})

	t.Run("deleted_diary", func(t *testing.T) {

		grant(reader.ID, "READ")

		assertLoginStatus(
			t,
			mutateDiaryRequest(
				router,
				http.MethodDelete,
				owner.Token,
				diary.ID,
				"",
			),
			http.StatusNoContent,
		)

		assertAccessGrantError(
			t,
			revoke(owner.Token, reader.ID),
			http.StatusNotFound,
			"DIARY_NOT_FOUND",
		)

		// Soft-deleting a diary preserves its grant records.

		assertDiaryGrantCount(
			t, db, diary.ID, reader.ID, 1,
		)
	})
}

func TestImmediateRevocationEnforcement(t *testing.T) {

	db := testutil.NewMySQL(t)

	router, manager := newDiaryTestRouter(t, db)

	users := make(map[string]accessTestUser)

	for _, username := range []string{
		"immediaterevokeowner",
		"immediaterevokeguest",
	} {

		registerLoginTestUser(t, router, username)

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

		users[username] = accessTestUser{
			ID:    identity.UserID,
			Token: token,
		}
	}

	owner := users["immediaterevokeowner"]
	guest := users["immediaterevokeguest"]

	originalToken := guest.Token

	diary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			owner.Token,
			`{
                "name":"Immediate Revocation Test",
                "isPrivate":false
            }`,
		),
	)

	guestDiary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			originalToken,
			`{
                "name":"Guest Personal Diary",
                "isPrivate":true
            }`,
		),
	)

	otherSharedDiary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			owner.Token,
			`{
                "name":"Unaffected Shared Diary",
                "isPrivate":false
            }`,
		),
	)

	for _, diaryID := range []int64{
		diary.ID,
		otherSharedDiary.ID,
	} {

		readGrantedAccess(
			t,
			grantAccessRequest(
				router,
				owner.Token,
				diaryID,
				grantAccessBody(
					guest.ID,
					"READ_WRITE",
				),
			),
		)
	}

	entriesPath := fmt.Sprintf(
		"/api/v1/diaries/%d/entries",
		diary.ID,
	)

	type createdEntry struct {
		ID      int64 `json:"id"`
		Version int64 `json:"version"`
	}

	createEntry := func(
		title string,
		private bool,
	) createdEntry {

		t.Helper()

		body := fmt.Sprintf(
			`{
                "title":%q,
                "description":"Original contribution",
                "occurredAt":"2026-11-30T12:00:00Z",
                "isPrivate":%t
            }`,
			title,
			private,
		)

		recorder := accessPermissionEntryRequest(
			router,
			http.MethodPost,
			originalToken,
			entriesPath,
			body,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusCreated,
		)

		var result struct {
			Data createdEntry `json:"data"`
		}

		if err := json.Unmarshal(
			recorder.Body.Bytes(),
			&result,
		); err != nil {
			t.Fatal(err)
		}

		if result.Data.ID <= 0 ||
			result.Data.Version <= 0 {

			t.Fatal("invalid created entry")
		}

		return result.Data
	}

	sharedEntry := createEntry(
		"Guest Shared Entry",
		false,
	)

	privateEntry := createEntry(
		"Guest Private Entry",
		true,
	)

	sharedEntryPath := fmt.Sprintf(
		"%s/%d",
		entriesPath,
		sharedEntry.ID,
	)

	privateEntryPath := fmt.Sprintf(
		"%s/%d",
		entriesPath,
		privateEntry.ID,
	)

	// Verify the guest can discover the diary before
	// access is revoked.

	before := readDiaryList(
		t,
		listDiariesRequest(
			router,
			originalToken,
			"",
		),
	)

	found := false

	for _, item := range before.Items {
		if item.ID == diary.ID {
			found = true
		}
	}

	if !found {
		t.Fatal("shared diary missing before revocation")
	}

	// Verify the guest can retrieve both entries.

	for _, path := range []string{
		sharedEntryPath,
		privateEntryPath,
	} {

		assertLoginStatus(
			t,
			accessPermissionEntryRequest(
				router,
				http.MethodGet,
				originalToken,
				path,
				"",
			),
			http.StatusOK,
		)
	}

	// Revoke access without replacing the guest's JWT.

	assertAccessRevoked(
		t,
		revokeAccessRequest(
			router,
			owner.Token,
			diary.ID,
			guest.ID,
		),
	)

	t.Run("diary_disappears_from_accessible_list", func(t *testing.T) {

		page := readDiaryList(
			t,
			listDiariesRequest(
				router,
				originalToken,
				"",
			),
		)

		expected := map[int64]bool{
			guestDiary.ID:       false,
			otherSharedDiary.ID: false,
		}

		if len(page.Items) != len(expected) {
			t.Fatalf(
				"expected %d diaries, got %d",
				len(expected),
				len(page.Items),
			)
		}

		for _, item := range page.Items {

			if _, ok := expected[item.ID]; !ok {
				t.Fatalf(
					"unexpected accessible diary %d",
					item.ID,
				)
			}

			expected[item.ID] = true
		}

		for id, found := range expected {
			if !found {
				t.Errorf(
					"expected accessible diary %d",
					id,
				)
			}
		}
	})

	t.Run("diary_retrieval_denied", func(t *testing.T) {

		assertLoginStatus(
			t,
			diaryByIDRequest(
				router,
				originalToken,
				diary.ID,
			),
			http.StatusNotFound,
		)
	})

	t.Run("entry_list_denied", func(t *testing.T) {

		assertLoginStatus(
			t,
			accessPermissionEntryRequest(
				router,
				http.MethodGet,
				originalToken,
				entriesPath,
				"",
			),
			http.StatusNotFound,
		)
	})

	t.Run("shared_entry_retrieval_denied", func(t *testing.T) {

		assertLoginStatus(
			t,
			accessPermissionEntryRequest(
				router,
				http.MethodGet,
				originalToken,
				sharedEntryPath,
				"",
			),
			http.StatusNotFound,
		)
	})

	t.Run("own_private_entry_retrieval_denied", func(t *testing.T) {

		assertLoginStatus(
			t,
			accessPermissionEntryRequest(
				router,
				http.MethodGet,
				originalToken,
				privateEntryPath,
				"",
			),
			http.StatusNotFound,
		)
	})

	t.Run("entry_creation_denied", func(t *testing.T) {

		assertLoginStatus(
			t,
			accessPermissionEntryRequest(
				router,
				http.MethodPost,
				originalToken,
				entriesPath,
				`{
                    "title":"Unauthorized Entry",
                    "description":"Must not be created",
                    "occurredAt":"2026-11-30T12:00:00Z",
                    "isPrivate":false
                }`,
			),
			http.StatusNotFound,
		)
	})

	t.Run("entry_update_denied", func(t *testing.T) {

		body := fmt.Sprintf(
			`{
                "title":"Unauthorized Update",
                "version":%d
            }`,
			sharedEntry.Version,
		)

		assertLoginStatus(
			t,
			accessPermissionEntryRequest(
				router,
				http.MethodPatch,
				originalToken,
				sharedEntryPath,
				body,
			),
			http.StatusNotFound,
		)
	})

	t.Run("entry_deletion_denied", func(t *testing.T) {

		assertLoginStatus(
			t,
			deleteEntryRequest(
				router,
				originalToken,
				diary.ID,
				sharedEntry.ID,
				sharedEntry.Version,
			),
			http.StatusNotFound,
		)
	})

	t.Run("original_entries_preserved", func(t *testing.T) {

		rows, err := db.QueryContext(
			t.Context(),
			`SELECT
                id,
                owner_id,
                title,
                version,
                is_private,
                deleted_at
             FROM diary_entries
             WHERE diary_id = ?`,
			diary.ID,
		)

		if err != nil {
			t.Fatal(err)
		}

		defer rows.Close()

		expected := map[int64]struct {
			title   string
			version int64
			private bool
		}{
			sharedEntry.ID: {
				title:   "Guest Shared Entry",
				version: sharedEntry.Version,
				private: false,
			},
			privateEntry.ID: {
				title:   "Guest Private Entry",
				version: privateEntry.Version,
				private: true,
			},
		}

		count := 0

		for rows.Next() {

			var id int64
			var ownerID int64
			var title string
			var version int64
			var private bool
			var deletedAt sql.NullTime

			if err := rows.Scan(
				&id,
				&ownerID,
				&title,
				&version,
				&private,
				&deletedAt,
			); err != nil {
				t.Fatal(err)
			}

			entry, ok := expected[id]

			if !ok {
				t.Fatalf("unexpected entry %d", id)
			}

			if ownerID != guest.ID ||
				title != entry.title ||
				version != entry.version ||
				private != entry.private ||
				deletedAt.Valid {

				t.Errorf(
					"original entry %d was modified",
					id,
				)
			}

			count++
		}

		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}

		if count != 2 {
			t.Errorf(
				"expected two preserved entries, got %d",
				count,
			)
		}
	})

	t.Run("owner_can_read_preserved_shared_entry", func(t *testing.T) {

		assertLoginStatus(
			t,
			accessPermissionEntryRequest(
				router,
				http.MethodGet,
				owner.Token,
				sharedEntryPath,
				"",
			),
			http.StatusOK,
		)
	})

	t.Run("owner_cannot_read_preserved_private_entry", func(t *testing.T) {

		assertLoginStatus(
			t,
			accessPermissionEntryRequest(
				router,
				http.MethodGet,
				owner.Token,
				privateEntryPath,
				"",
			),
			http.StatusNotFound,
		)
	})

	t.Run("other_diary_access_unaffected", func(t *testing.T) {

		for _, diaryID := range []int64{
			guestDiary.ID,
			otherSharedDiary.ID,
		} {

			assertLoginStatus(
				t,
				diaryByIDRequest(
					router,
					originalToken,
					diaryID,
				),
				http.StatusOK,
			)
		}
	})

	t.Run("session_remains_valid", func(t *testing.T) {

		identity, err :=
			manager.ValidateAccessToken(originalToken)

		if err != nil {
			t.Fatal(err)
		}

		if identity.UserID != guest.ID {
			t.Error("incorrect authenticated identity")
		}

		assertLoginStatus(
			t,
			authenticatedRequest(
				router,
				http.MethodGet,
				"/api/v1/users/me",
				originalToken,
			),
			http.StatusOK,
		)
	})

	t.Run("regrant_restores_access_with_original_token", func(t *testing.T) {

		readGrantedAccess(
			t,
			grantAccessRequest(
				router,
				owner.Token,
				diary.ID,
				grantAccessBody(
					guest.ID,
					"READ_WRITE",
				),
			),
		)

		assertLoginStatus(
			t,
			diaryByIDRequest(
				router,
				originalToken,
				diary.ID,
			),
			http.StatusOK,
		)

		for _, path := range []string{
			sharedEntryPath,
			privateEntryPath,
		} {

			assertLoginStatus(
				t,
				accessPermissionEntryRequest(
					router,
					http.MethodGet,
					originalToken,
					path,
					"",
				),
				http.StatusOK,
			)
		}
	})
}

func TestConcurrentAccessRevocations(t *testing.T) {

	db := testutil.NewMySQL(t)

	router, manager := newDiaryTestRouter(t, db)

	users := make(map[string]accessTestUser)

	for _, username := range []string{
		"concurrentrevokeowner",
		"concurrentrevokeguest",
	} {

		registerLoginTestUser(t, router, username)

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

		users[username] = accessTestUser{
			ID:    identity.UserID,
			Token: token,
		}
	}

	owner := users["concurrentrevokeowner"]
	guest := users["concurrentrevokeguest"]

	diary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			owner.Token,
			`{
                "name":"Concurrent Revocation Test",
                "isPrivate":false
            }`,
		),
	)

	readGrantedAccess(
		t,
		grantAccessRequest(
			router,
			owner.Token,
			diary.ID,
			grantAccessBody(
				guest.ID,
				"READ_WRITE",
			),
		),
	)

	start := make(chan struct{})

	results := make(
		chan *httptest.ResponseRecorder,
		2,
	)

	var wg sync.WaitGroup

	for i := 0; i < 2; i++ {

		wg.Add(1)

		go func() {

			defer wg.Done()

			<-start

			results <- revokeAccessRequest(
				router,
				owner.Token,
				diary.ID,
				guest.ID,
			)
		}()
	}

	close(start)

	wg.Wait()

	close(results)

	successCount := 0
	notFoundCount := 0

	for recorder := range results {

		switch recorder.Code {

		case http.StatusNoContent:

			successCount++

			assertAccessRevoked(t, recorder)

		case http.StatusNotFound:

			notFoundCount++

			assertAccessGrantError(
				t,
				recorder,
				http.StatusNotFound,
				"ACCESS_GRANT_NOT_FOUND",
			)

		default:

			t.Errorf(
				"unexpected status %d: %s",
				recorder.Code,
				recorder.Body.String(),
			)
		}
	}

	if successCount != 1 ||
		notFoundCount != 1 {

		t.Fatalf(
			"expected one success and one not found; got %d and %d",
			successCount,
			notFoundCount,
		)
	}

	assertDiaryGrantCount(
		t,
		db,
		diary.ID,
		guest.ID,
		0,
	)

	assertLoginStatus(
		t,
		diaryByIDRequest(
			router,
			guest.Token,
			diary.ID,
		),
		http.StatusNotFound,
	)

	assertLoginStatus(
		t,
		diaryByIDRequest(
			router,
			owner.Token,
			diary.ID,
		),
		http.StatusOK,
	)

	page := readCollaboratorList(
		t,
		listCollaboratorsRequest(
			router,
			owner.Token,
			diary.ID,
			"",
		),
	)

	if len(page.Items) != 0 {
		t.Error("expected empty collaborator list")
	}
}
