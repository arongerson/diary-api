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

func updateAccessRequest(
	router http.Handler,
	token string,
	diaryID int64,
	targetUserID int64,
	body string,
) *httptest.ResponseRecorder {

	path := fmt.Sprintf(
		"/api/v1/diaries/%d/access/%d",
		diaryID,
		targetUserID,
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

func readUpdatedAccess(
	t *testing.T,
	recorder *httptest.ResponseRecorder,
) dto.DiaryAccessResponse {

	t.Helper()

	assertLoginStatus(
		t,
		recorder,
		http.StatusOK,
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

func accessPermissionEntryRequest(
	router http.Handler,
	method string,
	token string,
	path string,
	body string,
) *httptest.ResponseRecorder {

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

func TestUpdateAccessPermissionIntegration(t *testing.T) {

	db := testutil.NewMySQL(t)

	router, manager := newDiaryTestRouter(t, db)

	users := make(map[string]accessTestUser)

	for _, username := range []string{
		"permissionowner",
		"permissionreader",
		"permissionwriter",
		"permissionstranger",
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

	owner := users["permissionowner"]
	reader := users["permissionreader"]
	writer := users["permissionwriter"]
	stranger := users["permissionstranger"]

	diary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			owner.Token,
			`{
                "name":"Permission Update Test",
                "isPrivate":false
            }`,
		),
	)

	original := readGrantedAccess(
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

	readGrantedAccess(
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

	// Set a known historical timestamp so that
	// timestamp assertions do not depend on sleeps.

	_, err := db.ExecContext(
		t.Context(),
		`UPDATE diary_access
         SET updated_at = '2025-01-01 00:00:00.000000'
         WHERE diary_id = ?
           AND user_id = ?`,
		diary.ID,
		reader.ID,
	)

	if err != nil {
		t.Fatal(err)
	}

	initialPage := readCollaboratorList(
		t,
		listCollaboratorsRequest(
			router,
			owner.Token,
			diary.ID,
			"",
		),
	)

	for _, item := range initialPage.Items {
		if item.UserID == reader.ID {
			original.UpdatedAt = item.UpdatedAt
		}
	}

	update := func(
		token string,
		userID int64,
		permission string,
	) *httptest.ResponseRecorder {

		return updateAccessRequest(
			router,
			token,
			diary.ID,
			userID,
			fmt.Sprintf(
				`{"permission":%q}`,
				permission,
			),
		)
	}

	t.Run("upgrade_read_to_read_write", func(t *testing.T) {

		result := readUpdatedAccess(
			t,
			update(
				owner.Token,
				reader.ID,
				"READ_WRITE",
			),
		)

		if result.Permission != "READ_WRITE" {
			t.Error("permission was not upgraded")
		}

		if result.DiaryID != diary.ID ||
			result.UserID != reader.ID {

			t.Error("incorrect grant identity")
		}

		if result.GrantedBy != original.GrantedBy ||
			!result.CreatedAt.Equal(original.CreatedAt) {

			t.Error("original grant attribution changed")
		}

		if !result.UpdatedAt.After(original.UpdatedAt) {
			t.Error("updatedAt did not advance")
		}
	})

	t.Run("updated_permission_visible_in_list", func(t *testing.T) {

		page := readCollaboratorList(
			t,
			listCollaboratorsRequest(
				router,
				owner.Token,
				diary.ID,
				"",
			),
		)

		found := false

		for _, item := range page.Items {
			if item.UserID == reader.ID {

				found = true

				if item.Permission != "READ_WRITE" {
					t.Error("incorrect listed permission")
				}
			}
		}

		if !found {
			t.Error("updated grant not found")
		}
	})

	t.Run("same_permission_is_no_op", func(t *testing.T) {

		first := readUpdatedAccess(
			t,
			update(
				owner.Token,
				reader.ID,
				"READ_WRITE",
			),
		)

		second := readUpdatedAccess(
			t,
			update(
				owner.Token,
				reader.ID,
				"READ_WRITE",
			),
		)

		if !first.UpdatedAt.Equal(second.UpdatedAt) ||
			!first.CreatedAt.Equal(second.CreatedAt) ||
			first.GrantedBy != second.GrantedBy {

			t.Error("no-op update modified grant")
		}
	})

	t.Run("downgrade_read_write_to_read", func(t *testing.T) {

		result := readUpdatedAccess(
			t,
			update(
				owner.Token,
				reader.ID,
				"READ",
			),
		)

		if result.Permission != "READ" {
			t.Error("permission was not downgraded")
		}

		if result.GrantedBy != original.GrantedBy ||
			!result.CreatedAt.Equal(original.CreatedAt) {

			t.Error("original grant attribution changed")
		}
	})

	errorTests := []struct {
		name       string
		token      string
		targetID   int64
		permission string
		wantStatus int
		wantCode   string
	}{
		{
			"reader_cannot_modify_own_access",
			reader.Token,
			reader.ID,
			"READ_WRITE",
			403,
			"ACCESS_MANAGEMENT_FORBIDDEN",
		},
		{
			"writer_cannot_modify_own_access",
			writer.Token,
			writer.ID,
			"READ",
			403,
			"ACCESS_MANAGEMENT_FORBIDDEN",
		},
		{
			"writer_cannot_modify_other_access",
			writer.Token,
			reader.ID,
			"READ_WRITE",
			403,
			"ACCESS_MANAGEMENT_FORBIDDEN",
		},
		{
			"stranger_cannot_modify_access",
			stranger.Token,
			reader.ID,
			"READ_WRITE",
			404,
			"DIARY_NOT_FOUND",
		},
		{
			"cannot_modify_owner",
			owner.Token,
			owner.ID,
			"READ",
			400,
			"CANNOT_MODIFY_OWNER_ACCESS",
		},
		{
			"missing_grant",
			owner.Token,
			stranger.ID,
			"READ",
			404,
			"ACCESS_GRANT_NOT_FOUND",
		},
		{
			"nonexistent_target_user",
			owner.Token,
			9223372036854775807,
			"READ",
			404,
			"ACCESS_GRANT_NOT_FOUND",
		},
		{
			"invalid_target_user",
			owner.Token,
			0,
			"READ",
			400,
			"INVALID_USER_ID",
		},
		{
			"invalid_permission",
			owner.Token,
			reader.ID,
			"ADMIN",
			400,
			"INVALID_PERMISSION",
		},
		{
			"unauthenticated",
			"",
			reader.ID,
			"READ",
			401,
			"UNAUTHORIZED",
		},
		{
			"invalid_token",
			"invalid-token",
			reader.ID,
			"READ",
			401,
			"UNAUTHORIZED",
		},
	}

	for _, tt := range errorTests {
		t.Run(tt.name, func(t *testing.T) {

			recorder := update(
				tt.token,
				tt.targetID,
				tt.permission,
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

	t.Run("missing_grant_not_created", func(t *testing.T) {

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

	t.Run("modify_dormant_grant", func(t *testing.T) {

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

		result := readUpdatedAccess(
			t,
			update(
				owner.Token,
				reader.ID,
				"READ_WRITE",
			),
		)

		if result.Permission != "READ_WRITE" {
			t.Error("dormant grant was not updated")
		}

		assertLoginStatus(
			t,
			diaryByIDRequest(
				router,
				reader.Token,
				diary.ID,
			),
			http.StatusNotFound,
		)
	})

	t.Run("private_diary_hidden_from_collaborator", func(t *testing.T) {

		assertAccessGrantError(
			t,
			update(
				reader.Token,
				reader.ID,
				"READ",
			),
			http.StatusNotFound,
			"DIARY_NOT_FOUND",
		)
	})

	t.Run("restore_sharing_with_updated_permission", func(t *testing.T) {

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

		found := false

		for _, item := range page.Items {
			if item.UserID == reader.ID {
				found = true

				if item.Permission != "READ_WRITE" {
					t.Error("updated permission was lost")
				}
			}
		}

		if !found {
			t.Error("grant not found")
		}
	})

	t.Run("deleted_target_user", func(t *testing.T) {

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

		assertAccessGrantError(
			t,
			update(
				owner.Token,
				writer.ID,
				"READ",
			),
			http.StatusNotFound,
			"ACCESS_GRANT_NOT_FOUND",
		)

		var permission string

		err = db.QueryRowContext(
			t.Context(),
			`SELECT permission
             FROM diary_access
             WHERE diary_id = ?
               AND user_id = ?`,
			diary.ID,
			writer.ID,
		).Scan(&permission)

		if err != nil {
			t.Fatal(err)
		}

		if permission != "READ_WRITE" {
			t.Error("deleted user's grant was modified")
		}
	})

	t.Run("deleted_diary", func(t *testing.T) {

		deletedDiary := readCreatedDiary(
			t,
			createDiaryRequest(
				router,
				owner.Token,
				`{
                    "name":"Deleted Permission Diary",
                    "isPrivate":false
                }`,
			),
		)

		readGrantedAccess(
			t,
			grantAccessRequest(
				router,
				owner.Token,
				deletedDiary.ID,
				grantAccessBody(
					reader.ID,
					"READ",
				),
			),
		)

		assertLoginStatus(
			t,
			mutateDiaryRequest(
				router,
				http.MethodDelete,
				owner.Token,
				deletedDiary.ID,
				"",
			),
			http.StatusNoContent,
		)

		assertAccessGrantError(
			t,
			updateAccessRequest(
				router,
				owner.Token,
				deletedDiary.ID,
				reader.ID,
				`{"permission":"READ_WRITE"}`,
			),
			http.StatusNotFound,
			"DIARY_NOT_FOUND",
		)
	})

	t.Run("nonexistent_diary", func(t *testing.T) {

		assertAccessGrantError(
			t,
			updateAccessRequest(
				router,
				owner.Token,
				9223372036854775807,
				reader.ID,
				`{"permission":"READ"}`,
			),
			http.StatusNotFound,
			"DIARY_NOT_FOUND",
		)
	})

	t.Run("grant_attribution_preserved", func(t *testing.T) {

		result := readUpdatedAccess(
			t,
			update(
				owner.Token,
				reader.ID,
				"READ",
			),
		)

		if result.GrantedBy != original.GrantedBy ||
			!result.CreatedAt.Equal(original.CreatedAt) {

			t.Error("original grant attribution changed")
		}

		if countAccessGrants(t, db, diary.ID) != 2 {
			t.Error("permission updates changed grant count")
		}
	})
}

func TestImmediatePermissionEnforcement(t *testing.T) {

	db := testutil.NewMySQL(t)

	router, manager := newDiaryTestRouter(t, db)

	users := make(map[string]accessTestUser)

	for _, username := range []string{
		"enforcementowner",
		"enforcementcollaborator",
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

	owner := users["enforcementowner"]
	collaborator := users["enforcementcollaborator"]

	diary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			owner.Token,
			`{
                "name":"Immediate Enforcement Test",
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
				collaborator.ID,
				"READ",
			),
		),
	)

	entriesPath := fmt.Sprintf(
		"/api/v1/diaries/%d/entries",
		diary.ID,
	)

	entryBody := `{
        "title":"Permission Enforcement Entry",
        "description":"Testing permission changes",
        "occurredAt":"2026-11-30T12:00:00Z",
        "isPrivate":false
    }`

	// Retain the original token throughout the test.
	// Do not authenticate the collaborator again.

	originalToken := collaborator.Token

	createEntry := func() *httptest.ResponseRecorder {

		return accessPermissionEntryRequest(
			router,
			http.MethodPost,
			originalToken,
			entriesPath,
			entryBody,
		)
	}

	setPermission := func(permission string) {

		t.Helper()

		readUpdatedAccess(
			t,
			updateAccessRequest(
				router,
				owner.Token,
				diary.ID,
				collaborator.ID,
				fmt.Sprintf(
					`{"permission":%q}`,
					permission,
				),
			),
		)
	}

	// 1. READ permission cannot create entries.
	//
	// Phase 4.5.4: an accessible diary with insufficient
	// write permissions returns 403 Forbidden.

	assertLoginStatus(
		t,
		createEntry(),
		http.StatusForbidden,
	)

	// 2. Upgrade to READ_WRITE.

	setPermission("READ_WRITE")

	// 3. The original token can now create entries.

	recorder := createEntry()

	assertLoginStatus(
		t,
		recorder,
		http.StatusCreated,
	)

	var created struct {
		Data struct {
			ID      int64 `json:"id"`
			Version int64 `json:"version"`
		} `json:"data"`
	}

	if err := json.Unmarshal(
		recorder.Body.Bytes(),
		&created,
	); err != nil {
		t.Fatal(err)
	}

	if created.Data.ID <= 0 ||
		created.Data.Version <= 0 {

		t.Fatal("invalid created entry")
	}

	entryPath := fmt.Sprintf(
		"%s/%d",
		entriesPath,
		created.Data.ID,
	)

	// 4. Downgrade to READ.

	setPermission("READ")

	t.Run("creation_denied_after_downgrade", func(t *testing.T) {

		assertLoginStatus(
			t,
			createEntry(),
			http.StatusForbidden,
		)
	})

	t.Run("retrieval_allowed_after_downgrade", func(t *testing.T) {

		assertLoginStatus(
			t,
			accessPermissionEntryRequest(
				router,
				http.MethodGet,
				originalToken,
				entryPath,
				"",
			),
			http.StatusOK,
		)
	})

	t.Run("update_denied_after_downgrade", func(t *testing.T) {

		body := fmt.Sprintf(
			`{
                "title":"Unauthorized Update",
                "version":%d
            }`,
			created.Data.Version,
		)

		assertLoginStatus(
			t,
			accessPermissionEntryRequest(
				router,
				http.MethodPatch,
				originalToken,
				entryPath,
				body,
			),
			http.StatusForbidden,
		)
	})

	t.Run("denied_update_did_not_modify_entry", func(t *testing.T) {

		var title string
		var version int64

		err := db.QueryRowContext(
			t.Context(),
			`SELECT title, version
             FROM diary_entries
             WHERE id = ?`,
			created.Data.ID,
		).Scan(&title, &version)

		if err != nil {
			t.Fatal(err)
		}

		if title != "Permission Enforcement Entry" ||
			version != created.Data.Version {

			t.Error("denied update modified the entry")
		}
	})

	t.Run("reupgrade_restores_write_access", func(t *testing.T) {

		setPermission("READ_WRITE")

		assertLoginStatus(
			t,
			createEntry(),
			http.StatusCreated,
		)
	})

	t.Run("token_remains_valid", func(t *testing.T) {

		identity, err :=
			manager.ValidateAccessToken(originalToken)

		if err != nil {
			t.Fatal(err)
		}

		if identity.UserID != collaborator.ID {
			t.Error("incorrect token identity")
		}

		assertLoginStatus(
			t,
			diaryByIDRequest(
				router,
				originalToken,
				diary.ID,
			),
			http.StatusOK,
		)
	})
}

func TestConcurrentPermissionUpdates(t *testing.T) {

	db := testutil.NewMySQL(t)

	router, manager := newDiaryTestRouter(t, db)

	users := make(map[string]accessTestUser)

	for _, username := range []string{
		"concurrentpermissionowner",
		"concurrentpermissiontarget",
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

	owner := users["concurrentpermissionowner"]
	target := users["concurrentpermissiontarget"]

	diary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			owner.Token,
			`{
                "name":"Concurrent Permission Test",
                "isPrivate":false
            }`,
		),
	)

	original := readGrantedAccess(
		t,
		grantAccessRequest(
			router,
			owner.Token,
			diary.ID,
			grantAccessBody(
				target.ID,
				"READ",
			),
		),
	)

	type updateResult struct {
		permission string
		recorder   *httptest.ResponseRecorder
	}

	start := make(chan struct{})

	results := make(chan updateResult, 2)

	var wg sync.WaitGroup

	for _, permission := range []string{
		"READ",
		"READ_WRITE",
	} {

		wg.Add(1)

		go func(permission string) {

			defer wg.Done()

			<-start

			recorder := updateAccessRequest(
				router,
				owner.Token,
				diary.ID,
				target.ID,
				fmt.Sprintf(
					`{"permission":%q}`,
					permission,
				),
			)

			results <- updateResult{
				permission: permission,
				recorder:   recorder,
			}

		}(permission)
	}

	close(start)

	wg.Wait()

	close(results)

	for result := range results {

		updated := readUpdatedAccess(
			t,
			result.recorder,
		)

		if updated.Permission != result.permission {
			t.Error("incorrect concurrent update response")
		}

		if updated.GrantedBy != original.GrantedBy ||
			!updated.CreatedAt.Equal(original.CreatedAt) {

			t.Error("concurrent update changed attribution")
		}
	}

	var finalPermission string

	err := db.QueryRowContext(
		t.Context(),
		`SELECT permission
         FROM diary_access
         WHERE diary_id = ?
           AND user_id = ?`,
		diary.ID,
		target.ID,
	).Scan(&finalPermission)

	if err != nil {
		t.Fatal(err)
	}

	if finalPermission != "READ" &&
		finalPermission != "READ_WRITE" {

		t.Errorf(
			"invalid final permission: %s",
			finalPermission,
		)
	}

	if countAccessGrants(t, db, diary.ID) != 1 {
		t.Error("concurrent updates changed grant count")
	}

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

	if page.Items[0].Permission != finalPermission {
		t.Error("listed permission differs from database")
	}
}
