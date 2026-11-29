//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"diary-api/tests/testutil"
)

func profileRequest(
	router http.Handler,
	token string,
) *httptest.ResponseRecorder {
	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/users/me",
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

func TestProfileIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	router, tokenManager := newIdentityTestRouter(t, db)

	const username = "profileuser"

	registerLoginTestUser(t, router, username)

	login := loginRequest(
		router,
		username,
		loginTestPassword,
	)

	assertLoginStatus(t, login, http.StatusOK)

	var loginBody struct {
		Data struct {
			AccessToken string `json:"accessToken"`
		} `json:"data"`
	}

	if err := json.Unmarshal(
		login.Body.Bytes(),
		&loginBody,
	); err != nil {
		t.Fatal(err)
	}

	token := loginBody.Data.AccessToken

	if token == "" {
		t.Fatal("missing access token")
	}

	identity, err := tokenManager.ValidateAccessToken(token)

	userID := identity.UserID

	if err != nil {
		t.Fatal(err)
	}

	t.Run("authenticated_profile", func(t *testing.T) {
		recorder := profileRequest(router, token)

		assertLoginStatus(t, recorder, http.StatusOK)

		var body struct {
			Data struct {
				ID          int64      `json:"id"`
				Username    string     `json:"username"`
				Email       string     `json:"email"`
				LastLoginAt *time.Time `json:"lastLoginAt"`
			} `json:"data"`
		}

		if err := json.Unmarshal(
			recorder.Body.Bytes(),
			&body,
		); err != nil {
			t.Fatal(err)
		}

		if body.Data.ID != userID {
			t.Fatal("incorrect profile ID")
		}

		if body.Data.Username != username {
			t.Fatal("incorrect username")
		}

		if body.Data.Email != username+"@example.com" {
			t.Fatal("incorrect email")
		}

		if body.Data.LastLoginAt == nil {
			t.Fatal("missing last login timestamp")
		}
	})

	t.Run("missing_token", func(t *testing.T) {
		recorder := profileRequest(router, "")

		assertLoginStatus(
			t,
			recorder,
			http.StatusUnauthorized,
		)
	})

	t.Run("tampered_token", func(t *testing.T) {
		recorder := profileRequest(
			router,
			token+"invalid",
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusUnauthorized,
		)
	})

	t.Run("locked_account_with_valid_token", func(t *testing.T) {
		_, err := db.ExecContext(
			t.Context(),
			`UPDATE users SET locked = TRUE WHERE id = ?`,
			userID,
		)

		if err != nil {
			t.Fatal(err)
		}

		recorder := profileRequest(router, token)

		assertLoginStatus(
			t,
			recorder,
			http.StatusUnauthorized,
		)

		_, err = db.ExecContext(
			t.Context(),
			`UPDATE users SET locked = FALSE WHERE id = ?`,
			userID,
		)

		if err != nil {
			t.Fatal(err)
		}

		recorder = profileRequest(router, token)

		assertLoginStatus(
			t,
			recorder,
			http.StatusOK,
		)
	})

	t.Run("deleted_account_with_valid_token", func(t *testing.T) {
		_, err := db.ExecContext(
			t.Context(),
			`UPDATE users SET deleted_at = ? WHERE id = ?`,
			time.Now().UTC(),
			userID,
		)

		if err != nil {
			t.Fatal(err)
		}

		recorder := profileRequest(router, token)

		assertLoginStatus(
			t,
			recorder,
			http.StatusUnauthorized,
		)
	})
}
