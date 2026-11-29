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

type mockAuthService struct {
	user   *domain.User
	err    error
	called bool
	input  service.RegisterInput
}

func (m *mockAuthService) Register(
	ctx context.Context,
	input service.RegisterInput,
) (*domain.User, error) {
	m.called = true
	m.input = input

	return m.user, m.err
}

const validRegistration = `{
	"username": "testuser",
	"password": "MySecurePassword123!",
	"email": "testuser@example.com"
}`

func TestRegisterHandler(t *testing.T) {
	tests := []struct {
		name           string
		body           string
		serviceError   error
		expectedStatus int
		expectedCode   string
		serviceCalled  bool
	}{
		{
			name:           "successful registration",
			body:           validRegistration,
			expectedStatus: http.StatusCreated,
			serviceCalled:  true,
		},
		{
			name:           "duplicate account",
			body:           validRegistration,
			serviceError:   domain.ErrUserAlreadyExists,
			expectedStatus: http.StatusConflict,
			expectedCode:   "USER_ALREADY_EXISTS",
			serviceCalled:  true,
		},
		{
			name:           "internal service error",
			body:           validRegistration,
			serviceError:   errors.New("database unavailable"),
			expectedStatus: http.StatusInternalServerError,
			expectedCode:   "INTERNAL_ERROR",
			serviceCalled:  true,
		},
		{
			name: "invalid registration fields",
			body: `{
				"username": "ab",
				"password": "short",
				"email": "invalid"
			}`,
			expectedStatus: http.StatusBadRequest,
			expectedCode:   "VALIDATION_ERROR",
		},
		{
			name:           "missing required fields",
			body:           `{}`,
			expectedStatus: http.StatusBadRequest,
			expectedCode:   "VALIDATION_ERROR",
		},
		{
			name:           "malformed JSON",
			body:           `{"username":`,
			expectedStatus: http.StatusBadRequest,
			expectedCode:   "INVALID_JSON",
		},
		{
			name:           "empty body",
			body:           "",
			expectedStatus: http.StatusBadRequest,
			expectedCode:   "INVALID_JSON",
		},
		{
			name: "unknown JSON field",
			body: `{
				"username": "testuser",
				"password": "MySecurePassword123!",
				"email": "testuser@example.com",
				"locked": false
			}`,
			expectedStatus: http.StatusBadRequest,
			expectedCode:   "INVALID_JSON",
		},
		{
			name:           "multiple JSON objects",
			body:           validRegistration + `{}`,
			expectedStatus: http.StatusBadRequest,
			expectedCode:   "INVALID_JSON",
		},
		{
			name: "oversized request",
			body: `{"username":"` +
				strings.Repeat("a", 20*1024) +
				`"}`,
			expectedStatus: http.StatusRequestEntityTooLarge,
			expectedCode:   "REQUEST_TOO_LARGE",
		},
		{
			name: "invalid phone number",
			body: `{
				"username": "testuser",
				"password": "MySecurePassword123!",
				"email": "testuser@example.com",
				"phoneNumber": "invalid"
			}`,
			expectedStatus: http.StatusBadRequest,
			expectedCode:   "VALIDATION_ERROR",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockAuthService{
				user: &domain.User{
					ID:           1,
					Username:     "testuser",
					Email:        "testuser@example.com",
					PasswordHash: "secret-password-hash",
				},
				err: tt.serviceError,
			}

			handler := NewAuthHandler(svc)

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/auth/register",
				strings.NewReader(tt.body),
			)

			req.Header.Set(
				"Content-Type",
				"application/json",
			)

			recorder := httptest.NewRecorder()

			handler.Register(recorder, req)

			if recorder.Code != tt.expectedStatus {
				t.Fatalf(
					"expected status %d, got %d: %s",
					tt.expectedStatus,
					recorder.Code,
					recorder.Body.String(),
				)
			}

			if svc.called != tt.serviceCalled {
				t.Errorf(
					"expected service called=%v, got %v",
					tt.serviceCalled,
					svc.called,
				)
			}

			if tt.expectedCode != "" {
				var result struct {
					Error struct {
						Code string `json:"code"`
					} `json:"error"`
				}

				if err := json.Unmarshal(
					recorder.Body.Bytes(),
					&result,
				); err != nil {
					t.Fatal(err)
				}

				if result.Error.Code != tt.expectedCode {
					t.Errorf(
						"expected code %s, got %s",
						tt.expectedCode,
						result.Error.Code,
					)
				}
			}

			body := recorder.Body.String()

			if strings.Contains(body, "secret-password-hash") {
				t.Error("password hash leaked in response")
			}

			if strings.Contains(body, "database unavailable") {
				t.Error("internal error leaked in response")
			}
		})
	}
}
