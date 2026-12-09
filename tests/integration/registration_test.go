//go:build integration

package integration

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"diary-api/internal/modules/identity"
	"diary-api/internal/platform/security"
	"diary-api/tests/testutil"

	"github.com/go-chi/chi/v5"
)

func TestRegistrationIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	router, _ := newIdentityTestRouter(t, db)

	register := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(
			http.MethodPost,
			"/api/v1/auth/register",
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

	const password = "MySecurePassword123!"

	const validRequest = `{
		"username": "integrationuser",
		"password": "MySecurePassword123!",
		"email": "integration@example.com",
		"phoneNumber": "+12025550123"
	}`

	t.Run("register and verify persisted account", func(t *testing.T) {
		recorder := register(validRequest)

		if recorder.Code != http.StatusCreated {
			t.Fatalf(
				"expected 201, got %d: %s",
				recorder.Code,
				recorder.Body.String(),
			)
		}

		var result struct {
			Data struct {
				ID       int64  `json:"id"`
				Username string `json:"username"`
				Email    string `json:"email"`
			} `json:"data"`
		}

		if err := json.Unmarshal(
			recorder.Body.Bytes(),
			&result,
		); err != nil {
			t.Fatal(err)
		}

		if result.Data.ID <= 0 {
			t.Fatal("invalid generated user ID")
		}

		if result.Data.Username != "integrationuser" {
			t.Error("unexpected username")
		}

		var storedHash string
		var storedEmail string
		var locked bool
		var emailVerified bool
		var twoFactorEnabled bool

		err := db.QueryRow(`
			SELECT
				password_hash,
				email,
				locked,
				email_verified,
				two_factor_enabled
			FROM users
			WHERE id = ?
		`, result.Data.ID).Scan(
			&storedHash,
			&storedEmail,
			&locked,
			&emailVerified,
			&twoFactorEnabled,
		)

		if err != nil {
			t.Fatalf("retrieve persisted user: %v", err)
		}

		if storedEmail != "integration@example.com" {
			t.Error("incorrect stored email")
		}

		if storedHash == password {
			t.Fatal("plaintext password was stored")
		}

		hasher := security.NewPasswordHasher()

		valid, err := hasher.Verify(password, storedHash)

		if err != nil || !valid {
			t.Fatalf(
				"stored password hash is invalid: %v",
				err,
			)
		}

		if locked || emailVerified || twoFactorEnabled {
			t.Error("unexpected default account state")
		}

		if strings.Contains(
			recorder.Body.String(),
			storedHash,
		) {
			t.Error("password hash leaked in response")
		}
	})

	t.Run("duplicate username", func(t *testing.T) {
		recorder := register(`{
			"username": "integrationuser",
			"password": "MySecurePassword123!",
			"email": "different@example.com"
		}`)

		if recorder.Code != http.StatusConflict {
			t.Fatalf(
				"expected 409, got %d: %s",
				recorder.Code,
				recorder.Body.String(),
			)
		}
	})

	t.Run("duplicate email", func(t *testing.T) {
		recorder := register(`{
			"username": "differentuser",
			"password": "MySecurePassword123!",
			"email": "integration@example.com"
		}`)

		if recorder.Code != http.StatusConflict {
			t.Fatalf(
				"expected 409, got %d: %s",
				recorder.Code,
				recorder.Body.String(),
			)
		}
	})

	t.Run("invalid registration", func(t *testing.T) {
		recorder := register(`{
			"username": "ab",
			"password": "short",
			"email": "invalid"
		}`)

		if recorder.Code != http.StatusBadRequest {
			t.Fatalf(
				"expected 400, got %d",
				recorder.Code,
			)
		}
	})

	t.Run("only one account was persisted", func(t *testing.T) {
		var count int

		if err := db.QueryRow(
			"SELECT COUNT(*) FROM users",
		).Scan(&count); err != nil {
			t.Fatal(err)
		}

		if count != 1 {
			t.Errorf(
				"expected one user, got %d",
				count,
			)
		}
	})
}

func TestConcurrentRegistration(t *testing.T) {
	db := testutil.NewMySQL(t)

	router, _ := newIdentityTestRouter(t, db)

	const body = `{
		"username": "concurrentuser",
		"password": "MySecurePassword123!",
		"email": "concurrent@example.com"
	}`

	const requestCount = 5

	results := make(chan int, requestCount)
	start := make(chan struct{})

	var wg sync.WaitGroup

	for i := 0; i < requestCount; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			<-start

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/auth/register",
				strings.NewReader(body),
			)

			// Isolate this test from registration rate limits
			// accumulated by other integration tests.
			req.RemoteAddr = "192.0.2.100:12345"

			req.Header.Set(
				"Content-Type",
				"application/json",
			)

			recorder := httptest.NewRecorder()

			router.ServeHTTP(recorder, req)

			results <- recorder.Code
		}()
	}

	close(start)

	wg.Wait()
	close(results)

	created := 0
	conflicts := 0

	for status := range results {
		switch status {
		case http.StatusCreated:
			created++

		case http.StatusConflict:
			conflicts++

		default:
			t.Errorf("unexpected HTTP status: %d", status)
		}
	}

	if created != 1 {
		t.Errorf("expected 1 success, got %d", created)
	}

	if conflicts != requestCount-1 {
		t.Errorf(
			"expected %d conflicts, got %d",
			requestCount-1,
			conflicts,
		)
	}

	var count int

	if err := db.QueryRow(
		"SELECT COUNT(*) FROM users",
	).Scan(&count); err != nil {
		t.Fatal(err)
	}

	if count != 1 {
		t.Errorf("expected 1 persisted user, got %d", count)
	}
}

func newIdentityTestRouter(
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

	module, err := identity.NewModule(
		db,
		tokenManager,
		30*24*time.Hour,
	)

	if err != nil {
		t.Fatal(err)
	}

	router := chi.NewRouter()

	router.Route("/api/v1", func(r chi.Router) {
		module.RegisterRoutes(r)
	})

	return router, tokenManager
}
