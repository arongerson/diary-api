package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"diary-api/internal/platform/security"
)

type mockTokenValidator struct {
	validateFunc func(string) (security.AuthenticatedIdentity, error)
}

func (m *mockTokenValidator) ValidateAccessToken(
	token string,
) (security.AuthenticatedIdentity, error) {
	return m.validateFunc(token)
}

type mockSessionValidator struct {
	active bool
	err    error
}

func (m *mockSessionValidator) IsActive(
	ctx context.Context,
	userID int64,
	familyID int64,
) (bool, error) {
	return m.active, m.err
}

func TestAuthenticate(t *testing.T) {
	tests := []struct {
		name         string
		headers      []string
		userID       int64
		tokenErr     error
		wantStatus   int
		wantValidate bool
		wantHandler  bool
	}{
		{
			name:         "valid_token",
			headers:      []string{"Bearer valid-token"},
			userID:       42,
			wantStatus:   http.StatusOK,
			wantValidate: true,
			wantHandler:  true,
		},
		{
			name:         "case_insensitive_scheme",
			headers:      []string{"bearer valid-token"},
			userID:       42,
			wantStatus:   http.StatusOK,
			wantValidate: true,
			wantHandler:  true,
		},
		{
			name:       "missing_header",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "empty_header",
			headers:    []string{""},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "missing_token",
			headers:    []string{"Bearer"},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "wrong_scheme",
			headers:    []string{"Basic valid-token"},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "extra_fields",
			headers:    []string{"Bearer valid-token extra"},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name: "multiple_authorization_headers",
			headers: []string{
				"Bearer valid-token",
				"Bearer another-token",
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:         "invalid_token",
			headers:      []string{"Bearer invalid-token"},
			tokenErr:     errors.New("invalid signature"),
			wantStatus:   http.StatusUnauthorized,
			wantValidate: true,
		},
		{
			name:         "invalid_user_ID",
			headers:      []string{"Bearer valid-token"},
			userID:       0,
			wantStatus:   http.StatusUnauthorized,
			wantValidate: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			validatorCalled := false
			handlerCalled := false

			validator := &mockTokenValidator{
				validateFunc: func(token string) (security.AuthenticatedIdentity, error) {
					validatorCalled = true

					return security.AuthenticatedIdentity{
						UserID:    tt.userID,
						SessionID: 7,
					}, tt.tokenErr
				},
			}

			next := http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					handlerCalled = true

					userID, ok := security.UserIDFromContext(
						r.Context(),
					)

					if !ok || userID != tt.userID {
						t.Error("incorrect authenticated user")
					}

					w.WriteHeader(http.StatusOK)
				},
			)

			sessions := &mockSessionValidator{
				active: true,
			}

			protected := Authenticate(validator, sessions)(next)

			req := httptest.NewRequest(
				http.MethodGet,
				"/protected",
				nil,
			)

			for _, header := range tt.headers {
				req.Header.Add(
					"Authorization",
					header,
				)
			}

			recorder := httptest.NewRecorder()

			protected.ServeHTTP(recorder, req)

			if recorder.Code != tt.wantStatus {
				t.Fatalf(
					"expected status %d, got %d",
					tt.wantStatus,
					recorder.Code,
				)
			}

			if validatorCalled != tt.wantValidate {
				t.Error("unexpected token validator invocation")
			}

			if handlerCalled != tt.wantHandler {
				t.Error("unexpected protected handler invocation")
			}

			if tt.wantStatus == http.StatusUnauthorized {
				if recorder.Header().Get(
					"WWW-Authenticate",
				) == "" {
					t.Error("missing authentication challenge")
				}

				var body struct {
					Error struct {
						Code string `json:"code"`
					} `json:"error"`
				}

				err := json.Unmarshal(
					recorder.Body.Bytes(),
					&body,
				)

				if err != nil {
					t.Fatal(err)
				}

				if body.Error.Code != "UNAUTHORIZED" {
					t.Error("incorrect error code")
				}
			}
		})
	}
}

func TestAuthenticateWithRealToken(t *testing.T) {
	manager, err := security.NewTokenManager(
		"test-secret-at-least-thirty-two-bytes-long",
		"diary-api",
		"diary-client",
		15*time.Minute,
	)

	if err != nil {
		t.Fatal(err)
	}

	token, err := manager.GenerateAccessToken(42, 7)

	if err != nil {
		t.Fatal(err)
	}

	next := http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			userID, ok := security.UserIDFromContext(
				r.Context(),
			)

			if !ok || userID != 42 {
				t.Fatal("incorrect authenticated user")
			}

			sessionID, ok := security.SessionIDFromContext(
				r.Context(),
			)

			if !ok || sessionID != 7 {
				t.Fatal("incorrect authenticated session")
			}

			w.WriteHeader(http.StatusOK)
		},
	)

	sessions := &mockSessionValidator{
		active: true,
	}

	protected := Authenticate(manager, sessions)(next)

	t.Run("valid_JWT", func(t *testing.T) {
		req := httptest.NewRequest(
			http.MethodGet,
			"/protected",
			nil,
		)

		req.Header.Set(
			"Authorization",
			"Bearer "+token,
		)

		recorder := httptest.NewRecorder()

		protected.ServeHTTP(recorder, req)

		if recorder.Code != http.StatusOK {
			t.Fatalf(
				"expected 200, got %d",
				recorder.Code,
			)
		}
	})

	t.Run("tampered_JWT", func(t *testing.T) {
		req := httptest.NewRequest(
			http.MethodGet,
			"/protected",
			nil,
		)

		req.Header.Set(
			"Authorization",
			"Bearer "+token+"invalid",
		)

		recorder := httptest.NewRecorder()

		protected.ServeHTTP(recorder, req)

		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf(
				"expected 401, got %d",
				recorder.Code,
			)
		}
	})
}
