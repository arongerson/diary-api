//go:build integration

package integration

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"diary-api/internal/modules/diary"
	"diary-api/internal/modules/diary/dto"
	"diary-api/internal/modules/identity"
	"diary-api/internal/platform/security"
	"diary-api/tests/testutil"

	"github.com/go-chi/chi/v5"
)

func newDiaryTestRouter(
	t *testing.T,
	db *sql.DB,
) (*chi.Mux, *security.TokenManager) {
	t.Helper()

	tokenManager, err := security.NewTokenManager(
		"integration-test-secret-at-least-32-bytes",
		"diary-api",
		"diary-client",
		15*time.Minute,
	)

	if err != nil {
		t.Fatal(err)
	}

	identityModule, err := identity.NewModule(
		db,
		tokenManager,
		30*24*time.Hour,
	)

	if err != nil {
		t.Fatal(err)
	}

	diaryModule := diary.NewModule(
		db,
		identityModule.AuthenticationMiddleware(),
	)

	router := chi.NewRouter()

	router.Route("/api/v1", func(r chi.Router) {
		identityModule.RegisterRoutes(r)
		diaryModule.RegisterRoutes(r)
	})

	return router, tokenManager
}

func createDiaryRequest(
	router http.Handler,
	token string,
	body string,
) *httptest.ResponseRecorder {
	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/diaries",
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

func readCreatedDiary(
	t *testing.T,
	recorder *httptest.ResponseRecorder,
) dto.DiaryResponse {
	t.Helper()

	assertLoginStatus(
		t,
		recorder,
		http.StatusCreated,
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

func TestCreateDiaryIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	router, tokenManager := newDiaryTestRouter(
		t,
		db,
	)

	const username = "diaryuser"

	registerLoginTestUser(t, router, username)

	tokens := readRefreshTestTokens(
		t,
		loginRequest(
			router,
			username,
			loginTestPassword,
		),
	)

	authenticated, err := tokenManager.ValidateAccessToken(
		tokens.AccessToken,
	)

	if err != nil {
		t.Fatal(err)
	}

	userID := authenticated.UserID

	t.Run("create_private_diary", func(t *testing.T) {
		recorder := createDiaryRequest(
			router,
			tokens.AccessToken,
			`{
                "name": "Personal Diary",
                "description": "Daily memories",
                "isPrivate": true
            }`,
		)

		created := readCreatedDiary(t, recorder)

		if created.ID <= 0 {
			t.Fatal("invalid diary ID")
		}

		if created.OwnerID != userID {
			t.Fatal("incorrect diary owner")
		}

		if created.Name != "Personal Diary" {
			t.Fatal("incorrect diary name")
		}

		if !created.IsPrivate {
			t.Fatal("expected private diary")
		}

		if created.CreatedAt.IsZero() ||
			created.UpdatedAt.IsZero() {
			t.Fatal("missing timestamps")
		}

		var persistedName string
		var persistedOwner int64
		var persistedPrivate bool
		var persistedDescription sql.NullString

		err := db.QueryRowContext(
			t.Context(),
			`SELECT
                 name,
                 owner_id,
                 is_private,
                 description
             FROM diaries
             WHERE id = ?`,
			created.ID,
		).Scan(
			&persistedName,
			&persistedOwner,
			&persistedPrivate,
			&persistedDescription,
		)

		if err != nil {
			t.Fatal(err)
		}

		if persistedName != created.Name {
			t.Error("persisted name mismatch")
		}

		if persistedOwner != userID {
			t.Error("persisted owner mismatch")
		}

		if !persistedPrivate {
			t.Error("persisted diary is not private")
		}

		if !persistedDescription.Valid ||
			persistedDescription.String != "Daily memories" {
			t.Error("persisted description mismatch")
		}
	})

	t.Run("private_by_default", func(t *testing.T) {
		created := readCreatedDiary(
			t,
			createDiaryRequest(
				router,
				tokens.AccessToken,
				`{"name":"Default Privacy"}`,
			),
		)

		if !created.IsPrivate {
			t.Fatal("diary must default to private")
		}

		if created.Description != nil {
			t.Fatal("expected nil description")
		}
	})

	t.Run("explicitly_shareable", func(t *testing.T) {
		created := readCreatedDiary(
			t,
			createDiaryRequest(
				router,
				tokens.AccessToken,
				`{
                    "name":"Family Diary",
                    "isPrivate":false
                }`,
			),
		)

		if created.IsPrivate {
			t.Fatal("expected shareable diary")
		}
	})

	t.Run("unauthenticated", func(t *testing.T) {
		assertLoginStatus(
			t,
			createDiaryRequest(
				router,
				"",
				`{"name":"Unauthorized"}`,
			),
			http.StatusUnauthorized,
		)
	})

	t.Run("invalid_token", func(t *testing.T) {
		assertLoginStatus(
			t,
			createDiaryRequest(
				router,
				"invalid-token",
				`{"name":"Unauthorized"}`,
			),
			http.StatusUnauthorized,
		)
	})

	t.Run("invalid_name", func(t *testing.T) {
		assertLoginStatus(
			t,
			createDiaryRequest(
				router,
				tokens.AccessToken,
				`{"name":"   "}`,
			),
			http.StatusBadRequest,
		)
	})

	t.Run("cannot_override_owner", func(t *testing.T) {
		assertLoginStatus(
			t,
			createDiaryRequest(
				router,
				tokens.AccessToken,
				`{
                    "name":"Unauthorized",
                    "ownerId":999
                }`,
			),
			http.StatusBadRequest,
		)
	})

	t.Run("revoked_session", func(t *testing.T) {
		recorder := authenticatedRequest(
			router,
			http.MethodPost,
			"/api/v1/auth/logout",
			tokens.AccessToken,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusNoContent,
		)

		assertLoginStatus(
			t,
			createDiaryRequest(
				router,
				tokens.AccessToken,
				`{"name":"Revoked Session Diary"}`,
			),
			http.StatusUnauthorized,
		)
	})

	var count int

	err = db.QueryRowContext(
		t.Context(),
		`SELECT COUNT(*)
         FROM diaries
         WHERE owner_id = ?`,
		userID,
	).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}

	if count != 3 {
		t.Fatalf(
			"expected 3 persisted diaries, got %d",
			count,
		)
	}
}
