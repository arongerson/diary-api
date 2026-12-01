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

func listCollaboratorsRequest(
	router http.Handler,
	token string,
	diaryID int64,
	query string,
) *httptest.ResponseRecorder {

	path := fmt.Sprintf(
		"/api/v1/diaries/%d/access%s",
		diaryID,
		query,
	)

	return authenticatedRequest(
		router,
		http.MethodGet,
		path,
		token,
	)
}

func readCollaboratorList(
	t *testing.T,
	recorder *httptest.ResponseRecorder,
) dto.DiaryAccessListResponse {

	t.Helper()

	assertLoginStatus(
		t,
		recorder,
		http.StatusOK,
	)

	var body struct {
		Data dto.DiaryAccessListResponse `json:"data"`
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

func assertCollaboratorIDs(
	t *testing.T,
	items []dto.DiaryCollaboratorResponse,
	expected ...int64,
) {
	t.Helper()

	if len(items) != len(expected) {
		t.Fatalf(
			"expected %d collaborators, got %d",
			len(expected),
			len(items),
		)
	}

	for i, userID := range expected {
		if items[i].UserID != userID {
			t.Errorf(
				"position %d: expected user %d, got %d",
				i,
				userID,
				items[i].UserID,
			)
		}
	}
}

func TestListDiaryCollaboratorsIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	router, manager := newDiaryTestRouter(t, db)

	users := make(map[string]accessTestUser)

	for _, username := range []string{
		"listaccessowner",
		"listaccessreader",
		"listaccesswriter",
		"listaccessthird",
		"listaccessstranger",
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

	owner := users["listaccessowner"]
	reader := users["listaccessreader"]
	writer := users["listaccesswriter"]
	third := users["listaccessthird"]
	stranger := users["listaccessstranger"]

	diary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			owner.Token,
			`{
                "name":"Collaborator List Test",
                "isPrivate":false
            }`,
		),
	)

	emptyDiary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			owner.Token,
			`{
                "name":"Empty Collaborator List",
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

	// Create grants through the public API.

	for _, grant := range []struct {
		userID     int64
		permission string
	}{
		{reader.ID, "READ"},
		{writer.ID, "READ_WRITE"},
		{third.ID, "READ"},
	} {
		readGrantedAccess(
			t,
			grantAccessRequest(
				router,
				owner.Token,
				diary.ID,
				grantAccessBody(
					grant.userID,
					grant.permission,
				),
			),
		)
	}

	// Give all grants identical timestamps.
	//
	// This verifies that user_id is a reliable
	// secondary ordering field.

	_, err := db.ExecContext(
		t.Context(),
		`UPDATE diary_access
         SET created_at = '2026-11-30 12:00:00.000000'
         WHERE diary_id = ?`,
		diary.ID,
	)

	if err != nil {
		t.Fatal(err)
	}

	// Prepare a deleted diary.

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

	list := func(
		token string,
		query string,
	) *httptest.ResponseRecorder {
		return listCollaboratorsRequest(
			router,
			token,
			diary.ID,
			query,
		)
	}

	t.Run("owner_lists_collaborators", func(t *testing.T) {
		page := readCollaboratorList(
			t,
			list(owner.Token, ""),
		)

		assertCollaboratorIDs(
			t,
			page.Items,
			third.ID,
			writer.ID,
			reader.ID,
		)

		if page.Pagination.Limit != 20 ||
			page.Pagination.Offset != 0 ||
			page.Pagination.HasMore {

			t.Error("incorrect default pagination")
		}

		expected := map[int64]struct {
			username   string
			permission string
		}{
			reader.ID: {
				"listaccessreader",
				"READ",
			},
			writer.ID: {
				"listaccesswriter",
				"READ_WRITE",
			},
			third.ID: {
				"listaccessthird",
				"READ",
			},
		}

		for _, item := range page.Items {
			want := expected[item.UserID]

			if item.DiaryID != diary.ID ||
				item.Username != want.username ||
				item.Permission != want.permission ||
				item.GrantedBy != owner.ID ||
				item.CreatedAt.IsZero() ||
				item.UpdatedAt.IsZero() {

				t.Errorf(
					"incorrect collaborator: %+v",
					item,
				)
			}
		}
	})

	t.Run("owner_not_in_collaborator_list", func(t *testing.T) {
		page := readCollaboratorList(
			t,
			list(owner.Token, ""),
		)

		for _, item := range page.Items {
			if item.UserID == owner.ID {
				t.Error("owner must not appear as collaborator")
			}
		}
	})

	t.Run("first_page", func(t *testing.T) {
		page := readCollaboratorList(
			t,
			list(owner.Token, "?limit=2&offset=0"),
		)

		assertCollaboratorIDs(
			t,
			page.Items,
			third.ID,
			writer.ID,
		)

		if !page.Pagination.HasMore ||
			page.Pagination.Limit != 2 ||
			page.Pagination.Offset != 0 {

			t.Error("incorrect first page")
		}
	})

	t.Run("second_page", func(t *testing.T) {
		page := readCollaboratorList(
			t,
			list(owner.Token, "?limit=2&offset=2"),
		)

		assertCollaboratorIDs(
			t,
			page.Items,
			reader.ID,
		)

		if page.Pagination.HasMore ||
			page.Pagination.Limit != 2 ||
			page.Pagination.Offset != 2 {

			t.Error("incorrect second page")
		}
	})

	t.Run("offset_beyond_results", func(t *testing.T) {
		page := readCollaboratorList(
			t,
			list(owner.Token, "?limit=2&offset=100"),
		)

		assertCollaboratorIDs(t, page.Items)

		if page.Pagination.HasMore {
			t.Error("unexpected additional page")
		}
	})

	t.Run("empty_diary", func(t *testing.T) {
		page := readCollaboratorList(
			t,
			listCollaboratorsRequest(
				router,
				owner.Token,
				emptyDiary.ID,
				"",
			),
		)

		assertCollaboratorIDs(t, page.Items)

		if page.Pagination.HasMore {
			t.Error("unexpected additional page")
		}
	})

	t.Run("sensitive_information_not_exposed", func(t *testing.T) {
		recorder := list(owner.Token, "")

		assertLoginStatus(
			t,
			recorder,
			http.StatusOK,
		)

		var body struct {
			Data struct {
				Items []map[string]json.RawMessage `json:"items"`
			} `json:"data"`
		}

		if err := json.Unmarshal(
			recorder.Body.Bytes(),
			&body,
		); err != nil {
			t.Fatal(err)
		}

		allowed := map[string]bool{
			"diaryId":    true,
			"userId":     true,
			"username":   true,
			"permission": true,
			"grantedBy":  true,
			"createdAt":  true,
			"updatedAt":  true,
		}

		if len(body.Data.Items) != 3 {
			t.Fatal("expected three collaborators")
		}

		for _, item := range body.Data.Items {
			if len(item) != len(allowed) {
				t.Error("unexpected number of response fields")
			}

			for key := range item {
				if !allowed[key] {
					t.Errorf(
						"unexpected response field: %s",
						key,
					)
				}
			}

			for key := range allowed {
				if _, ok := item[key]; !ok {
					t.Errorf(
						"missing response field: %s",
						key,
					)
				}
			}
		}
	})

	errorTests := []struct {
		name       string
		token      string
		diaryID    int64
		query      string
		wantStatus int
		wantCode   string
	}{
		{
			"reader_forbidden",
			reader.Token,
			diary.ID,
			"",
			403,
			"ACCESS_MANAGEMENT_FORBIDDEN",
		},
		{
			"writer_forbidden",
			writer.Token,
			diary.ID,
			"",
			403,
			"ACCESS_MANAGEMENT_FORBIDDEN",
		},
		{
			"stranger_not_found",
			stranger.Token,
			diary.ID,
			"",
			404,
			"DIARY_NOT_FOUND",
		},
		{
			"deleted_diary",
			owner.Token,
			deletedDiary.ID,
			"",
			404,
			"DIARY_NOT_FOUND",
		},
		{
			"nonexistent_diary",
			owner.Token,
			9223372036854775807,
			"",
			404,
			"DIARY_NOT_FOUND",
		},
		{
			"invalid_diary_id",
			owner.Token,
			0,
			"",
			400,
			"INVALID_DIARY_ID",
		},
		{
			"invalid_limit",
			owner.Token,
			diary.ID,
			"?limit=101",
			400,
			"INVALID_PAGINATION",
		},
		{
			"negative_offset",
			owner.Token,
			diary.ID,
			"?offset=-1",
			400,
			"INVALID_PAGINATION",
		},
		{
			"duplicate_limit",
			owner.Token,
			diary.ID,
			"?limit=2&limit=3",
			400,
			"INVALID_PAGINATION",
		},
		{
			"unauthenticated",
			"",
			diary.ID,
			"",
			401,
			"UNAUTHORIZED",
		},
		{
			"invalid_token",
			"invalid-token",
			diary.ID,
			"",
			401,
			"UNAUTHORIZED",
		},
	}

	for _, tt := range errorTests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := listCollaboratorsRequest(
				router,
				tt.token,
				tt.diaryID,
				tt.query,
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

	t.Run("owner_lists_dormant_grants", func(t *testing.T) {
		recorder := mutateDiaryRequest(
			router,
			http.MethodPatch,
			owner.Token,
			diary.ID,
			`{"isPrivate":true}`,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusOK,
		)

		page := readCollaboratorList(
			t,
			list(owner.Token, ""),
		)

		assertCollaboratorIDs(
			t,
			page.Items,
			third.ID,
			writer.ID,
			reader.ID,
		)
	})

	t.Run("private_diary_hidden_from_reader", func(t *testing.T) {
		assertAccessGrantError(
			t,
			list(reader.Token, ""),
			http.StatusNotFound,
			"DIARY_NOT_FOUND",
		)
	})

	t.Run("private_diary_hidden_from_writer", func(t *testing.T) {
		assertAccessGrantError(
			t,
			list(writer.Token, ""),
			http.StatusNotFound,
			"DIARY_NOT_FOUND",
		)
	})

	t.Run("restore_diary_sharing", func(t *testing.T) {
		recorder := mutateDiaryRequest(
			router,
			http.MethodPatch,
			owner.Token,
			diary.ID,
			`{"isPrivate":false}`,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusOK,
		)

		assertAccessGrantError(
			t,
			list(reader.Token, ""),
			http.StatusForbidden,
			"ACCESS_MANAGEMENT_FORBIDDEN",
		)
	})

	t.Run("deleted_user_excluded", func(t *testing.T) {
		_, err := db.ExecContext(
			t.Context(),
			`UPDATE users
             SET deleted_at = CURRENT_TIMESTAMP(6)
             WHERE id = ?`,
			third.ID,
		)

		if err != nil {
			t.Fatal(err)
		}

		page := readCollaboratorList(
			t,
			list(owner.Token, ""),
		)

		assertCollaboratorIDs(
			t,
			page.Items,
			writer.ID,
			reader.ID,
		)
	})

	t.Run("deleted_user_filtered_before_pagination", func(t *testing.T) {
		page := readCollaboratorList(
			t,
			list(owner.Token, "?limit=2"),
		)

		assertCollaboratorIDs(
			t,
			page.Items,
			writer.ID,
			reader.ID,
		)

		if page.Pagination.HasMore {
			t.Error("deleted user affected pagination")
		}
	})

	t.Run("listing_does_not_delete_grants", func(t *testing.T) {
		count := countAccessGrants(
			t,
			db,
			diary.ID,
		)

		if count != 3 {
			t.Errorf(
				"expected three stored grants, got %d",
				count,
			)
		}
	})
}
