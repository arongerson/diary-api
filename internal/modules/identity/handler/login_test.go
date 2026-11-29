package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/modules/identity/service"
)

type mockLoginService struct {
	loginFunc func(
		context.Context,
		service.LoginInput,
	) (*service.LoginResult, error)
}

func (m *mockLoginService) Login(
	ctx context.Context,
	input service.LoginInput,
) (*service.LoginResult, error) {
	return m.loginFunc(ctx, input)
}

func TestLoginHandler(t *testing.T) {
	const validBody = `{
        "identifier": "testuser",
        "password": "MySecurePassword123!"
    }`

	tests := []struct {
		name       string
		body       string
		serviceErr error
		wantStatus int
		wantCode   string
		wantCall   bool
	}{
		{
			name:       "successful_login",
			body:       validBody,
			wantStatus: http.StatusOK,
			wantCall:   true,
		},
		{
			name:       "invalid_credentials",
			body:       validBody,
			serviceErr: domain.ErrInvalidCredentials,
			wantStatus: http.StatusUnauthorized,
			wantCode:   "INVALID_CREDENTIALS",
			wantCall:   true,
		},
		{
			name:       "two_factor_required",
			body:       validBody,
			serviceErr: domain.ErrTwoFactorRequired,
			wantStatus: http.StatusForbidden,
			wantCode:   "TWO_FACTOR_REQUIRED",
			wantCall:   true,
		},
		{
			name:       "internal_error",
			body:       validBody,
			serviceErr: errors.New("database unavailable"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_ERROR",
			wantCall:   true,
		},
		{
			name:       "missing_identifier",
			body:       `{"password":"test-password"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "missing_password",
			body:       `{"identifier":"testuser"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "blank_identifier",
			body:       `{"identifier":"   ","password":"test"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "malformed_json",
			body:       `{"identifier":`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "INVALID_JSON",
		},
		{
			name:       "empty_body",
			body:       "",
			wantStatus: http.StatusBadRequest,
			wantCode:   "INVALID_JSON",
		},
		{
			name: "unknown_field",
			body: `{
                "identifier":"testuser",
                "password":"test-password",
                "admin":true
            }`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "INVALID_JSON",
		},
		{
			name:       "multiple_json_objects",
			body:       validBody + `{}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "INVALID_JSON",
		},
		{
			name: "oversized_request",
			body: `{"identifier":"testuser","password":"` +
				strings.Repeat("a", 20*1024) + `"}`,
			wantStatus: http.StatusRequestEntityTooLarge,
			wantCode:   "REQUEST_TOO_LARGE",
		},
		{
			name: "password_too_long",
			body: `{"identifier":"testuser","password":"` +
				strings.Repeat("a", 129) + `"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "VALIDATION_ERROR",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false

			svc := &mockLoginService{
				loginFunc: func(
					ctx context.Context,
					input service.LoginInput,
				) (*service.LoginResult, error) {
					called = true

					if input.Identifier != "testuser" {
						t.Error("incorrect identifier")
					}

					if input.Password != "MySecurePassword123!" {
						t.Error("incorrect password")
					}

					if tt.serviceErr != nil {
						return nil, tt.serviceErr
					}

					return &service.LoginResult{
						AccessToken: "test-token",
						ExpiresIn:   900,
						User: &domain.User{
							ID:           42,
							Username:     "testuser",
							Email:        "test@example.com",
							PasswordHash: "secret-password-hash",
						},
					}, nil
				},
			}

			handler := NewLoginHandler(svc)

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/auth/login",
				strings.NewReader(tt.body),
			)

			req.Header.Set(
				"Content-Type",
				"application/json",
			)

			recorder := httptest.NewRecorder()

			handler.Login(recorder, req)

			if recorder.Code != tt.wantStatus {
				t.Fatalf(
					"expected status %d, got %d: %s",
					tt.wantStatus,
					recorder.Code,
					recorder.Body.String(),
				)
			}

			if called != tt.wantCall {
				t.Error("unexpected login service invocation")
			}

			if recorder.Header().Get("Cache-Control") != "no-store" {
				t.Error("missing no-store cache directive")
			}

			var body struct {
				Data struct {
					AccessToken string `json:"accessToken"`
					TokenType   string `json:"tokenType"`
					ExpiresIn   int64  `json:"expiresIn"`
				} `json:"data"`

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

			if body.Error.Code != tt.wantCode {
				t.Errorf(
					"expected error code %q, got %q",
					tt.wantCode,
					body.Error.Code,
				)
			}

			if tt.wantStatus == http.StatusOK {
				if body.Data.AccessToken != "test-token" {
					t.Error("incorrect access token")
				}

				if body.Data.TokenType != "Bearer" {
					t.Error("incorrect token type")
				}

				if body.Data.ExpiresIn != 900 {
					t.Error("incorrect expiration duration")
				}
			}

			rawBody := recorder.Body.String()

			for _, secret := range []string{
				"secret-password-hash",
				"database unavailable",
				"MySecurePassword123!",
			} {
				if strings.Contains(rawBody, secret) {
					t.Error("response contains sensitive information")
				}
			}

			if tt.wantStatus != http.StatusOK &&
				body.Data.AccessToken != "" {
				t.Error("failed login returned an access token")
			}
		})
	}
}
