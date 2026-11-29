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
	"diary-api/internal/platform/security"
)

type mockUserService struct {
	profileFunc func(
		context.Context,
		int64,
	) (*domain.User, error)
}

func (m *mockUserService) GetProfile(
	ctx context.Context,
	userID int64,
) (*domain.User, error) {
	return m.profileFunc(ctx, userID)
}

func TestGetProfileHandler(t *testing.T) {
	tests := []struct {
		name       string
		userID     int64
		serviceErr error
		wantStatus int
		wantCall   bool
	}{
		{
			name:       "successful_profile",
			userID:     42,
			wantStatus: http.StatusOK,
			wantCall:   true,
		},
		{
			name:       "missing_authentication",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "user_not_found",
			userID:     42,
			serviceErr: domain.ErrUserNotFound,
			wantStatus: http.StatusUnauthorized,
			wantCall:   true,
		},
		{
			name:       "locked_account",
			userID:     42,
			serviceErr: domain.ErrAccountLocked,
			wantStatus: http.StatusUnauthorized,
			wantCall:   true,
		},
		{
			name:       "invalid_credentials",
			userID:     42,
			serviceErr: domain.ErrInvalidCredentials,
			wantStatus: http.StatusUnauthorized,
			wantCall:   true,
		},
		{
			name:       "internal_error",
			userID:     42,
			serviceErr: errors.New("database unavailable"),
			wantStatus: http.StatusInternalServerError,
			wantCall:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false

			svc := &mockUserService{
				profileFunc: func(
					ctx context.Context,
					userID int64,
				) (*domain.User, error) {
					called = true

					if userID != tt.userID {
						t.Error("incorrect user ID")
					}

					if tt.serviceErr != nil {
						return nil, tt.serviceErr
					}

					return &domain.User{
						ID:            userID,
						Username:      "testuser",
						Email:         "test@example.com",
						PasswordHash:  "secret-password-hash",
						EmailVerified: true,
					}, nil
				},
			}

			handler := NewUserHandler(svc)

			req := httptest.NewRequest(
				http.MethodGet,
				"/api/v1/users/me?userId=999",
				nil,
			)

			if tt.userID > 0 {
				req = req.WithContext(
					security.WithUserID(
						req.Context(),
						tt.userID,
					),
				)
			}

			recorder := httptest.NewRecorder()

			handler.GetProfile(recorder, req)

			if recorder.Code != tt.wantStatus {
				t.Fatalf(
					"expected %d, got %d: %s",
					tt.wantStatus,
					recorder.Code,
					recorder.Body.String(),
				)
			}

			if called != tt.wantCall {
				t.Error("unexpected service invocation")
			}

			if recorder.Header().Get("Cache-Control") != "no-store" {
				t.Error("missing no-store directive")
			}

			raw := recorder.Body.String()

			for _, secret := range []string{
				"secret-password-hash",
				"passwordHash",
				"failedLoginAttempts",
				"lockedUntil",
				"database unavailable",
			} {
				if strings.Contains(raw, secret) {
					t.Errorf(
						"sensitive information exposed: %s",
						secret,
					)
				}
			}

			if tt.wantStatus == http.StatusOK {
				var body struct {
					Data struct {
						ID            int64  `json:"id"`
						Username      string `json:"username"`
						EmailVerified bool   `json:"emailVerified"`
					} `json:"data"`
				}

				if err := json.Unmarshal(
					recorder.Body.Bytes(),
					&body,
				); err != nil {
					t.Fatal(err)
				}

				if body.Data.ID != tt.userID {
					t.Fatal("incorrect profile ID")
				}

				if body.Data.Username != "testuser" {
					t.Fatal("incorrect username")
				}

				if !body.Data.EmailVerified {
					t.Fatal("incorrect verification status")
				}
			}

			if tt.wantStatus == http.StatusUnauthorized {
				if recorder.Header().Get("WWW-Authenticate") == "" {
					t.Fatal("missing authentication challenge")
				}
			}
		})
	}
}
