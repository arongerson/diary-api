package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/dto"
	"diary-api/internal/modules/diary/service"
	"diary-api/internal/platform/security"

	"github.com/go-chi/chi/v5"
)

type mockAccessGrantService struct {
	grantFunc func(
		context.Context,
		service.GrantAccessInput,
	) (*domain.DiaryAccess, error)
}

func (m *mockAccessGrantService) Grant(
	ctx context.Context,
	input service.GrantAccessInput,
) (*domain.DiaryAccess, error) {
	return m.grantFunc(ctx, input)
}

func TestGrantAccessHandler(t *testing.T) {
	const validBody = `{
        "userId":17,
        "permission":"READ_WRITE"
    }`

	tests := []struct {
		name       string
		path       string
		body       string
		unauth     bool
		serviceErr error
		wantStatus int
		wantCode   string
		wantCall   bool
	}{
		{
			name:       "success",
			body:       validBody,
			wantStatus: 201,
			wantCall:   true,
		},
		{
			name:       "unauthenticated",
			body:       validBody,
			unauth:     true,
			wantStatus: 401,
			wantCode:   "UNAUTHORIZED",
		},
		{
			name:       "invalid_diary_id",
			path:       "/diaries/abc/access",
			body:       validBody,
			wantStatus: 400,
			wantCode:   "INVALID_DIARY_ID",
		},
		{
			name:       "zero_diary_id",
			path:       "/diaries/0/access",
			body:       validBody,
			wantStatus: 400,
			wantCode:   "INVALID_DIARY_ID",
		},
		{
			name:       "malformed_json",
			body:       `{"userId":`,
			wantStatus: 400,
			wantCode:   "INVALID_JSON",
		},
		{
			name:       "empty_body",
			body:       "",
			wantStatus: 400,
			wantCode:   "INVALID_JSON",
		},
		{
			name:       "null_body",
			body:       `null`,
			wantStatus: 400,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "array_body",
			body:       `[]`,
			wantStatus: 400,
			wantCode:   "INVALID_JSON",
		},
		{
			name: "actor_override",
			body: `{
                "userId":17,
                "permission":"READ",
                "grantedBy":99
            }`,
			wantStatus: 400,
			wantCode:   "INVALID_JSON",
		},
		{
			name: "diary_override",
			body: `{
                "userId":17,
                "permission":"READ",
                "diaryId":99
            }`,
			wantStatus: 400,
			wantCode:   "INVALID_JSON",
		},
		{
			name:       "multiple_json_objects",
			body:       validBody + `{}`,
			wantStatus: 400,
			wantCode:   "INVALID_JSON",
		},
		{
			name: "incorrect_user_id_type",
			body: `{
                "userId":"17",
                "permission":"READ"
            }`,
			wantStatus: 400,
			wantCode:   "INVALID_JSON",
		},
		{
			name: "oversized_body",
			body: `{"permission":"` +
				strings.Repeat("A", 5000) + `"}`,
			wantStatus: 413,
			wantCode:   "REQUEST_TOO_LARGE",
		},
		{
			name:       "invalid_grant",
			body:       validBody,
			serviceErr: domain.ErrInvalidAccessGrant,
			wantStatus: 400,
			wantCode:   "VALIDATION_ERROR",
			wantCall:   true,
		},
		{
			name:       "self_grant",
			body:       validBody,
			serviceErr: domain.ErrSelfAccessGrant,
			wantStatus: 400,
			wantCode:   "SELF_ACCESS_GRANT",
			wantCall:   true,
		},
		{
			name:       "forbidden",
			body:       validBody,
			serviceErr: domain.ErrAccessManagementForbidden,
			wantStatus: 403,
			wantCode:   "ACCESS_MANAGEMENT_FORBIDDEN",
			wantCall:   true,
		},
		{
			name:       "diary_not_found",
			body:       validBody,
			serviceErr: domain.ErrDiaryNotFound,
			wantStatus: 404,
			wantCode:   "DIARY_NOT_FOUND",
			wantCall:   true,
		},
		{
			name:       "target_not_found",
			body:       validBody,
			serviceErr: domain.ErrTargetUserNotFound,
			wantStatus: 404,
			wantCode:   "TARGET_USER_NOT_FOUND",
			wantCall:   true,
		},
		{
			name:       "private_diary",
			body:       validBody,
			serviceErr: domain.ErrDiaryIsPrivate,
			wantStatus: 409,
			wantCode:   "DIARY_IS_PRIVATE",
			wantCall:   true,
		},
		{
			name:       "duplicate_grant",
			body:       validBody,
			serviceErr: domain.ErrDiaryAccessExists,
			wantStatus: 409,
			wantCode:   "DIARY_ACCESS_EXISTS",
			wantCall:   true,
		},
		{
			name:       "database_failure",
			body:       validBody,
			serviceErr: errors.New("database failure"),
			wantStatus: 500,
			wantCode:   "INTERNAL_ERROR",
			wantCall:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false

			now := time.Now().UTC()

			svc := &mockAccessGrantService{
				grantFunc: func(
					ctx context.Context,
					input service.GrantAccessInput,
				) (*domain.DiaryAccess, error) {
					called = true

					if input.ActorID != 5 ||
						input.DiaryID != 42 ||
						input.TargetUserID != 17 ||
						input.Permission !=
							domain.PermissionReadWrite {

						t.Error("incorrect service input")
					}

					if tt.serviceErr != nil {
						return nil, tt.serviceErr
					}

					return &domain.DiaryAccess{
						DiaryID:    input.DiaryID,
						UserID:     input.TargetUserID,
						Permission: input.Permission,
						GrantedBy:  input.ActorID,
						CreatedAt:  now,
						UpdatedAt:  now,
					}, nil
				},
			}

			h := NewAccessHandler(svc)

			router := chi.NewRouter()

			router.Post(
				"/diaries/{id}/access",
				h.Grant,
			)

			path := tt.path

			if path == "" {
				path = "/diaries/42/access"
			}

			req := httptest.NewRequest(
				http.MethodPost,
				path,
				strings.NewReader(tt.body),
			)

			req.Header.Set(
				"Content-Type",
				"application/json",
			)

			if !tt.unauth {
				req = req.WithContext(
					security.WithIdentity(
						req.Context(),
						security.AuthenticatedIdentity{
							UserID:    5,
							SessionID: 7,
						},
					),
				)
			}

			recorder := httptest.NewRecorder()

			router.ServeHTTP(recorder, req)

			if recorder.Code != tt.wantStatus {
				t.Fatalf(
					"expected %d, got %d: %s",
					tt.wantStatus,
					recorder.Code,
					recorder.Body.String(),
				)
			}

			if called != tt.wantCall {
				t.Error("unexpected service call")
			}

			if recorder.Header().Get("Cache-Control") !=
				"no-store" {

				t.Error("missing no-store header")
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
						"expected code %s, got %s",
						tt.wantCode,
						body.Error.Code,
					)
				}
			}

			if tt.wantStatus == http.StatusCreated {
				var body struct {
					Data dto.DiaryAccessResponse `json:"data"`
				}

				if err := json.Unmarshal(
					recorder.Body.Bytes(),
					&body,
				); err != nil {
					t.Fatal(err)
				}

				if body.Data.DiaryID != 42 ||
					body.Data.UserID != 17 ||
					body.Data.GrantedBy != 5 ||
					body.Data.Permission != "READ_WRITE" ||
					!body.Data.CreatedAt.Equal(now) ||
					!body.Data.UpdatedAt.Equal(now) {

					t.Error("incorrect access response")
				}
			}

			if tt.wantStatus ==
				http.StatusInternalServerError {

				if strings.Contains(
					recorder.Body.String(),
					"database failure",
				) {
					t.Error("internal error leaked")
				}
			}
		})
	}
}
