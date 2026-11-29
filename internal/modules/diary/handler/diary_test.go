package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/dto"
	"diary-api/internal/modules/diary/service"
	"diary-api/internal/platform/security"
)

type mockDiaryService struct {
	createFunc func(
		context.Context,
		service.CreateDiaryInput,
	) (*domain.Diary, error)
}

func (m *mockDiaryService) Create(
	ctx context.Context,
	input service.CreateDiaryInput,
) (*domain.Diary, error) {
	return m.createFunc(ctx, input)
}

func TestCreateDiaryHandler(t *testing.T) {
	internalError := errors.New(
		"sensitive database failure",
	)

	tests := []struct {
		name          string
		body          string
		authenticated bool
		serviceErr    error
		wantStatus    int
		wantCode      string
		wantService   bool
	}{
		{
			name:          "successful_creation",
			body:          `{"name":"My Diary"}`,
			authenticated: true,
			wantStatus:    http.StatusCreated,
			wantService:   true,
		},
		{
			name:       "unauthenticated",
			body:       `{"name":"My Diary"}`,
			wantStatus: http.StatusUnauthorized,
			wantCode:   "UNAUTHORIZED",
		},
		{
			name:          "malformed_json",
			body:          `{"name":`,
			authenticated: true,
			wantStatus:    http.StatusBadRequest,
			wantCode:      "INVALID_JSON",
		},
		{
			name:          "empty_body",
			body:          "",
			authenticated: true,
			wantStatus:    http.StatusBadRequest,
			wantCode:      "INVALID_JSON",
		},
		{
			name:          "unknown_field",
			body:          `{"name":"My Diary","unknown":true}`,
			authenticated: true,
			wantStatus:    http.StatusBadRequest,
			wantCode:      "INVALID_JSON",
		},
		{
			name:          "attempt_to_override_owner",
			body:          `{"name":"My Diary","ownerId":999}`,
			authenticated: true,
			wantStatus:    http.StatusBadRequest,
			wantCode:      "INVALID_JSON",
		},
		{
			name:          "multiple_json_values",
			body:          `{"name":"My Diary"} {}`,
			authenticated: true,
			wantStatus:    http.StatusBadRequest,
			wantCode:      "INVALID_JSON",
		},
		{
			name:          "invalid_privacy_type",
			body:          `{"name":"My Diary","isPrivate":"false"}`,
			authenticated: true,
			wantStatus:    http.StatusBadRequest,
			wantCode:      "INVALID_JSON",
		},
		{
			name: "oversized_request",
			body: `{"name":"` +
				strings.Repeat("a", 20*1024) +
				`"}`,
			authenticated: true,
			wantStatus:    http.StatusRequestEntityTooLarge,
			wantCode:      "REQUEST_TOO_LARGE",
		},
		{
			name:          "invalid_diary",
			body:          `{"name":""}`,
			authenticated: true,
			serviceErr:    domain.ErrInvalidDiary,
			wantStatus:    http.StatusBadRequest,
			wantCode:      "INVALID_DIARY",
			wantService:   true,
		},
		{
			name:          "invalid_owner",
			body:          `{"name":"My Diary"}`,
			authenticated: true,
			serviceErr:    domain.ErrInvalidOwner,
			wantStatus:    http.StatusUnauthorized,
			wantCode:      "UNAUTHORIZED",
			wantService:   true,
		},
		{
			name:          "internal_failure",
			body:          `{"name":"My Diary"}`,
			authenticated: true,
			serviceErr:    internalError,
			wantStatus:    http.StatusInternalServerError,
			wantCode:      "INTERNAL_ERROR",
			wantService:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			serviceCalled := false

			svc := &mockDiaryService{
				createFunc: func(
					ctx context.Context,
					input service.CreateDiaryInput,
				) (*domain.Diary, error) {
					serviceCalled = true

					if input.OwnerID != 42 {
						t.Error("incorrect authenticated owner")
					}

					if tt.serviceErr != nil {
						return nil, tt.serviceErr
					}

					return &domain.Diary{
						ID:        100,
						OwnerID:   input.OwnerID,
						Name:      input.Name,
						IsPrivate: true,
					}, nil
				},
			}

			handler := NewDiaryHandler(svc)

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/diaries",
				strings.NewReader(tt.body),
			)

			req.Header.Set(
				"Content-Type",
				"application/json",
			)

			if tt.authenticated {
				req = req.WithContext(
					security.WithIdentity(
						req.Context(),
						security.AuthenticatedIdentity{
							UserID:    42,
							SessionID: 7,
						},
					),
				)
			}

			recorder := httptest.NewRecorder()

			handler.Create(recorder, req)

			if recorder.Code != tt.wantStatus {
				t.Fatalf(
					"expected status %d, got %d: %s",
					tt.wantStatus,
					recorder.Code,
					recorder.Body.String(),
				)
			}

			if serviceCalled != tt.wantService {
				t.Error("unexpected service call")
			}

			if recorder.Header().Get("Cache-Control") != "no-store" {
				t.Error("missing no-store header")
			}

			if strings.Contains(
				recorder.Body.String(),
				internalError.Error(),
			) {
				t.Error("internal error leaked to client")
			}

			if tt.wantCode != "" {
				var body struct {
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
						"expected error code %s, got %s",
						tt.wantCode,
						body.Error.Code,
					)
				}

				return
			}

			var body struct {
				Data dto.DiaryResponse `json:"data"`
			}

			if err := json.Unmarshal(
				recorder.Body.Bytes(),
				&body,
			); err != nil {
				t.Fatal(err)
			}

			if body.Data.ID != 100 {
				t.Error("incorrect diary ID")
			}

			if body.Data.OwnerID != 42 {
				t.Error("incorrect diary owner")
			}

			if body.Data.Name != "My Diary" {
				t.Error("incorrect diary name")
			}

			if !body.Data.IsPrivate {
				t.Error("expected private diary")
			}

			if recorder.Header().Get("Location") !=
				"/api/v1/diaries/100" {
				t.Error("incorrect Location header")
			}
		})
	}
}
