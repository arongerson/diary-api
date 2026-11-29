//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"diary-api/tests/testutil"
)

type refreshTestTokens struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
}

func readRefreshTestTokens(
	t *testing.T,
	recorder *httptest.ResponseRecorder,
) refreshTestTokens {
	t.Helper()

	assertLoginStatus(t, recorder, http.StatusOK)

	var body struct {
		Data refreshTestTokens `json:"data"`
	}

	if err := json.Unmarshal(
		recorder.Body.Bytes(),
		&body,
	); err != nil {
		t.Fatal(err)
	}

	if body.Data.AccessToken == "" {
		t.Fatal("missing access token")
	}

	if len(body.Data.RefreshToken) != 43 {
		t.Fatal("invalid refresh token length")
	}

	return body.Data
}

func refreshRequest(
	router http.Handler,
	token string,
) *httptest.ResponseRecorder {
	body, err := json.Marshal(
		map[string]string{
			"refreshToken": token,
		},
	)

	if err != nil {
		panic(err)
	}

	return postJSON(
		router,
		"/api/v1/auth/refresh",
		string(body),
	)
}

func TestRefreshRotation(t *testing.T) {
	db := testutil.NewMySQL(t)
	router, tokenManager := newIdentityTestRouter(t, db)

	const username = "refreshuser"

	registerLoginTestUser(t, router, username)

	initial := readRefreshTestTokens(
		t,
		loginRequest(
			router,
			username,
			loginTestPassword,
		),
	)

	rotated := readRefreshTestTokens(
		t,
		refreshRequest(
			router,
			initial.RefreshToken,
		),
	)

	if initial.RefreshToken == rotated.RefreshToken {
		t.Fatal("refresh token was not rotated")
	}

	initialIdentity, err := tokenManager.ValidateAccessToken(
		initial.AccessToken,
	)

	if err != nil {
		t.Fatal(err)
	}

	rotatedIdentity, err := tokenManager.ValidateAccessToken(
		rotated.AccessToken,
	)

	if err != nil {
		t.Fatal(err)
	}

	if initialIdentity != rotatedIdentity {
		t.Fatal("identity changed during refresh")
	}

	var total int
	var consumed int
	var families int

	err = db.QueryRowContext(
		t.Context(),
		`SELECT
         COUNT(*),
         COUNT(consumed_at),
         COUNT(DISTINCT family_id)
     FROM auth_sessions
     WHERE user_id = ?`,
		initialIdentity.UserID,
	).Scan(&total, &consumed, &families)

	if err != nil {
		t.Fatal(err)
	}

	if total != 2 || consumed != 1 || families != 1 {
		t.Fatalf(
			"unexpected state: total=%d consumed=%d families=%d",
			total,
			consumed,
			families,
		)
	}

	var expirationCount int

	err = db.QueryRowContext(
		t.Context(),
		`SELECT COUNT(DISTINCT expires_at)
     FROM auth_sessions
     WHERE user_id = ?`,
		initialIdentity.UserID,
	).Scan(&expirationCount)

	if err != nil {
		t.Fatal(err)
	}

	if expirationCount != 1 {
		t.Fatal("rotation extended session expiration")
	}
}

func TestRefreshReplay(t *testing.T) {
	db := testutil.NewMySQL(t)
	router, _ := newIdentityTestRouter(t, db)

	const username = "replayuser"

	registerLoginTestUser(t, router, username)

	login := func() refreshTestTokens {
		return readRefreshTestTokens(
			t,
			loginRequest(
				router,
				username,
				loginTestPassword,
			),
		)
	}

	deviceA := login()
	deviceB := login()

	rotatedA := readRefreshTestTokens(
		t,
		refreshRequest(
			router,
			deviceA.RefreshToken,
		),
	)

	// Replaying the consumed token revokes family A.
	assertLoginStatus(
		t,
		refreshRequest(
			router,
			deviceA.RefreshToken,
		),
		http.StatusUnauthorized,
	)

	assertLoginStatus(
		t,
		profileRequest(
			router,
			deviceA.AccessToken,
		),
		http.StatusUnauthorized,
	)

	assertLoginStatus(
		t,
		profileRequest(
			router,
			rotatedA.AccessToken,
		),
		http.StatusUnauthorized,
	)

	assertLoginStatus(
		t,
		profileRequest(
			router,
			deviceB.AccessToken,
		),
		http.StatusOK,
	)

	// The replacement token must also fail.
	assertLoginStatus(
		t,
		refreshRequest(
			router,
			rotatedA.RefreshToken,
		),
		http.StatusUnauthorized,
	)

	// The independent device B must still work.
	readRefreshTestTokens(
		t,
		refreshRequest(
			router,
			deviceB.RefreshToken,
		),
	)

	var revokedFamilies int

	err := db.QueryRowContext(
		t.Context(),
		`SELECT COUNT(*)
         FROM auth_session_families
         WHERE revoked_at IS NOT NULL`,
	).Scan(&revokedFamilies)

	if err != nil {
		t.Fatal(err)
	}

	if revokedFamilies != 1 {
		t.Fatalf(
			"expected one revoked family, got %d",
			revokedFamilies,
		)
	}
}

func TestConcurrentRefresh(t *testing.T) {
	db := testutil.NewMySQL(t)
	router, _ := newIdentityTestRouter(t, db)

	const username = "concurrentrefresh"

	registerLoginTestUser(t, router, username)

	initial := readRefreshTestTokens(
		t,
		loginRequest(
			router,
			username,
			loginTestPassword,
		),
	)

	const requests = 5

	start := make(chan struct{})
	results := make(
		chan *httptest.ResponseRecorder,
		requests,
	)

	var wg sync.WaitGroup

	for i := 0; i < requests; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			<-start

			results <- refreshRequest(
				router,
				initial.RefreshToken,
			)
		}()
	}

	close(start)
	wg.Wait()
	close(results)

	var successful int
	var unauthorized int
	var replacementToken string

	for recorder := range results {
		switch recorder.Code {
		case http.StatusOK:
			successful++

			tokens := readRefreshTestTokens(
				t,
				recorder,
			)

			replacementToken = tokens.RefreshToken

		case http.StatusUnauthorized:
			unauthorized++

		default:
			t.Fatalf(
				"unexpected status: %d",
				recorder.Code,
			)
		}
	}

	if successful != 1 ||
		unauthorized != requests-1 {
		t.Fatalf(
			"success=%d unauthorized=%d",
			successful,
			unauthorized,
		)
	}

	// Strict replay detection revokes even the
	// replacement issued by the successful request.
	assertLoginStatus(
		t,
		refreshRequest(
			router,
			replacementToken,
		),
		http.StatusUnauthorized,
	)

	var count int

	err := db.QueryRowContext(
		t.Context(),
		`SELECT COUNT(*) FROM auth_sessions`,
	).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}

	if count != 2 {
		t.Fatalf(
			"expected exactly two tokens, got %d",
			count,
		)
	}
}
