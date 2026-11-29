//go:build integration

package integration

import (
	"database/sql"
	"diary-api/tests/testutil"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const loginTestPassword = "MySecurePassword123!"

func postJSON(
	router http.Handler,
	path string,
	body string,
) *httptest.ResponseRecorder {
	req := httptest.NewRequest(
		http.MethodPost,
		path,
		strings.NewReader(body),
	)

	req.Header.Set(
		"Content-Type",
		"application/json",
	)

	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, req)

	return recorder
}

func registerLoginTestUser(
	t *testing.T,
	router http.Handler,
	username string,
) {
	t.Helper()

	body, err := json.Marshal(map[string]string{
		"username": username,
		"email":    username + "@example.com",
		"password": loginTestPassword,
	})

	if err != nil {
		t.Fatal(err)
	}

	recorder := postJSON(
		router,
		"/api/v1/auth/register",
		string(body),
	)

	if recorder.Code != http.StatusCreated {
		t.Fatalf(
			"registration failed: %d %s",
			recorder.Code,
			recorder.Body.String(),
		)
	}
}

func loginRequest(
	router http.Handler,
	identifier string,
	password string,
) *httptest.ResponseRecorder {
	body, err := json.Marshal(map[string]string{
		"identifier": identifier,
		"password":   password,
	})

	if err != nil {
		panic(err)
	}

	return postJSON(
		router,
		"/api/v1/auth/login",
		string(body),
	)
}

type loginAccountState struct {
	ID                  int64
	FailedLoginAttempts int
	Locked              bool
	LockedUntil         sql.NullTime
	LastLoginAt         sql.NullTime
}

func getLoginAccountState(
	t *testing.T,
	db *sql.DB,
	username string,
) loginAccountState {
	t.Helper()

	var state loginAccountState

	err := db.QueryRowContext(
		t.Context(),
		`
        SELECT
            id,
            failed_login_attempts,
            locked,
            locked_until,
            last_login_at
        FROM users
        WHERE username = ?
        `,
		username,
	).Scan(
		&state.ID,
		&state.FailedLoginAttempts,
		&state.Locked,
		&state.LockedUntil,
		&state.LastLoginAt,
	)

	if err != nil {
		t.Fatal(err)
	}

	return state
}

func assertLoginStatus(
	t *testing.T,
	recorder *httptest.ResponseRecorder,
	expected int,
) {
	t.Helper()

	if recorder.Code != expected {
		t.Fatalf(
			"expected status %d, got %d: %s",
			expected,
			recorder.Code,
			recorder.Body.String(),
		)
	}
}

func TestLoginIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	router, tokenManager := newIdentityTestRouter(t, db)

	const username = "loginuser"

	registerLoginTestUser(t, router, username)

	t.Run("login_with_username", func(t *testing.T) {
		recorder := loginRequest(
			router,
			username,
			loginTestPassword,
		)

		assertLoginStatus(t, recorder, http.StatusOK)

		var response struct {
			Data struct {
				AccessToken string `json:"accessToken"`
				TokenType   string `json:"tokenType"`
				ExpiresIn   int64  `json:"expiresIn"`
			} `json:"data"`
		}

		err := json.Unmarshal(
			recorder.Body.Bytes(),
			&response,
		)

		if err != nil {
			t.Fatal(err)
		}

		if response.Data.AccessToken == "" {
			t.Fatal("missing access token")
		}

		if response.Data.TokenType != "Bearer" {
			t.Fatal("incorrect token type")
		}

		if response.Data.ExpiresIn != 900 {
			t.Fatal("incorrect token expiration")
		}

		identity, err := tokenManager.ValidateAccessToken(response.Data.AccessToken)

		if err != nil {
			t.Fatalf("invalid access token: %v", err)
		}

		state := getLoginAccountState(t, db, username)

		if identity.UserID != state.ID {
			t.Fatal("token belongs to incorrect user")
		}

		if identity.SessionID <= 0 {
			t.Fatal("token contains invalid session ID")
		}

		if !state.LastLoginAt.Valid {
			t.Fatal("last login timestamp was not updated")
		}

		if state.FailedLoginAttempts != 0 {
			t.Fatal("unexpected failed login attempts")
		}
	})

	t.Run("login_with_email", func(t *testing.T) {
		recorder := loginRequest(
			router,
			username+"@example.com",
			loginTestPassword,
		)

		assertLoginStatus(t, recorder, http.StatusOK)
	})

	t.Run("incorrect_password", func(t *testing.T) {
		recorder := loginRequest(
			router,
			username,
			"incorrect-password",
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusUnauthorized,
		)

		state := getLoginAccountState(t, db, username)

		if state.FailedLoginAttempts != 1 {
			t.Fatalf(
				"expected 1 failed attempt, got %d",
				state.FailedLoginAttempts,
			)
		}

		if state.LockedUntil.Valid {
			t.Fatal("account locked prematurely")
		}
	})

	t.Run("nonexistent_account", func(t *testing.T) {
		recorder := loginRequest(
			router,
			"nonexistent-user",
			loginTestPassword,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusUnauthorized,
		)
	})

	t.Run("successful_login_resets_failures", func(t *testing.T) {
		recorder := loginRequest(
			router,
			username,
			loginTestPassword,
		)

		assertLoginStatus(t, recorder, http.StatusOK)

		state := getLoginAccountState(t, db, username)

		if state.FailedLoginAttempts != 0 {
			t.Fatal("failed login counter was not reset")
		}

		if state.LockedUntil.Valid {
			t.Fatal("temporary lock was not cleared")
		}
	})
}

func TestLoginLockout(t *testing.T) {
	db := testutil.NewMySQL(t)

	router, _ := newIdentityTestRouter(t, db)

	const username = "lockoutuser"

	registerLoginTestUser(t, router, username)

	for i := 1; i <= 5; i++ {
		recorder := loginRequest(
			router,
			username,
			"incorrect-password",
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusUnauthorized,
		)

		state := getLoginAccountState(t, db, username)

		if state.FailedLoginAttempts != i {
			t.Fatalf(
				"expected %d failed attempts, got %d",
				i,
				state.FailedLoginAttempts,
			)
		}

		if i < 5 && state.LockedUntil.Valid {
			t.Fatal("account locked prematurely")
		}
	}

	state := getLoginAccountState(t, db, username)

	if !state.LockedUntil.Valid {
		t.Fatal("lockout timestamp was not set")
	}

	remaining := time.Until(state.LockedUntil.Time)

	if remaining < 14*time.Minute ||
		remaining > 15*time.Minute {
		t.Fatalf(
			"unexpected lockout duration: %v",
			remaining,
		)
	}

	if state.Locked {
		t.Fatal("temporary lockout became permanent")
	}

	// Correct password must not bypass the lockout.
	recorder := loginRequest(
		router,
		username,
		loginTestPassword,
	)

	assertLoginStatus(
		t,
		recorder,
		http.StatusUnauthorized,
	)

	// Additional failures must not extend the lockout.
	recorder = loginRequest(
		router,
		username,
		"incorrect-password",
	)

	assertLoginStatus(
		t,
		recorder,
		http.StatusUnauthorized,
	)

	updated := getLoginAccountState(t, db, username)

	if updated.FailedLoginAttempts != 5 {
		t.Fatal("failure counter changed during lockout")
	}

	if !updated.LockedUntil.Valid ||
		!updated.LockedUntil.Time.Equal(state.LockedUntil.Time) {
		t.Fatal("lockout timestamp changed")
	}

	// Simulate the expiration of the lockout.
	_, err := db.ExecContext(
		t.Context(),
		`
        UPDATE users
        SET locked_until = ?
        WHERE username = ?
        `,
		time.Now().UTC().Add(-time.Minute),
		username,
	)

	if err != nil {
		t.Fatal(err)
	}

	recorder = loginRequest(
		router,
		username,
		loginTestPassword,
	)

	assertLoginStatus(t, recorder, http.StatusOK)

	state = getLoginAccountState(t, db, username)

	if state.FailedLoginAttempts != 0 {
		t.Fatal("failure counter was not reset")
	}

	if state.LockedUntil.Valid {
		t.Fatal("expired lockout was not cleared")
	}

	if !state.LastLoginAt.Valid {
		t.Fatal("last login timestamp was not updated")
	}
}

func TestConcurrentFailedLogin(t *testing.T) {
	db := testutil.NewMySQL(t)

	router, _ := newIdentityTestRouter(t, db)

	const username = "concurrentloginuser"
	const attempts = 10

	registerLoginTestUser(t, router, username)

	var wg sync.WaitGroup

	start := make(chan struct{})
	results := make(chan int, attempts)

	for i := 0; i < attempts; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			<-start

			recorder := loginRequest(
				router,
				username,
				"incorrect-password",
			)

			results <- recorder.Code
		}()
	}

	// Release all waiting goroutines.
	close(start)

	wg.Wait()

	close(results)

	for status := range results {
		if status != http.StatusUnauthorized {
			t.Errorf(
				"expected status 401, got %d",
				status,
			)
		}
	}

	state := getLoginAccountState(t, db, username)

	if state.FailedLoginAttempts != 5 {
		t.Fatalf(
			"expected exactly 5 failed attempts, got %d",
			state.FailedLoginAttempts,
		)
	}

	if !state.LockedUntil.Valid {
		t.Fatal("account was not temporarily locked")
	}

	if !state.LockedUntil.Time.After(time.Now().UTC()) {
		t.Fatal("lockout timestamp is not in the future")
	}

	if state.LastLoginAt.Valid {
		t.Fatal("failed attempts updated last login timestamp")
	}

	recorder := loginRequest(
		router,
		username,
		loginTestPassword,
	)

	assertLoginStatus(
		t,
		recorder,
		http.StatusUnauthorized,
	)
}

func TestLoginRestrictedAccounts(t *testing.T) {
	db := testutil.NewMySQL(t)

	router, _ := newIdentityTestRouter(t, db)

	t.Run("permanently_locked_account", func(t *testing.T) {
		const username = "permanentlylocked"

		registerLoginTestUser(t, router, username)

		_, err := db.ExecContext(
			t.Context(),
			`UPDATE users SET locked = TRUE
             WHERE username = ?`,
			username,
		)

		if err != nil {
			t.Fatal(err)
		}

		recorder := loginRequest(
			router,
			username,
			loginTestPassword,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusUnauthorized,
		)

		state := getLoginAccountState(t, db, username)

		if state.LastLoginAt.Valid {
			t.Fatal("locked account authenticated")
		}
	})

	t.Run("two_factor_enabled_account", func(t *testing.T) {
		const username = "twofactoruser"

		registerLoginTestUser(t, router, username)

		_, err := db.ExecContext(
			t.Context(),
			`UPDATE users SET two_factor_enabled = TRUE
             WHERE username = ?`,
			username,
		)

		if err != nil {
			t.Fatal(err)
		}

		recorder := loginRequest(
			router,
			username,
			loginTestPassword,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusForbidden,
		)

		if !strings.Contains(
			recorder.Body.String(),
			"TWO_FACTOR_REQUIRED",
		) {
			t.Fatal("missing two-factor error code")
		}

		if strings.Contains(
			recorder.Body.String(),
			`"accessToken"`,
		) {
			t.Fatal("access token issued without 2FA")
		}

		state := getLoginAccountState(t, db, username)

		if state.LastLoginAt.Valid {
			t.Fatal("incomplete authentication recorded as login")
		}
	})

	t.Run("deleted_account", func(t *testing.T) {
		const username = "deletedloginuser"

		registerLoginTestUser(t, router, username)

		_, err := db.ExecContext(
			t.Context(),
			`UPDATE users SET deleted_at = ?
             WHERE username = ?`,
			time.Now().UTC(),
			username,
		)

		if err != nil {
			t.Fatal(err)
		}

		recorder := loginRequest(
			router,
			username,
			loginTestPassword,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusUnauthorized,
		)
	})
}
