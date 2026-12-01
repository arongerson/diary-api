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
	"diary-api/internal/platform/security"

	"github.com/go-chi/chi/v5"
)

type mockAccessUpdateHandlerService struct {
	updateFunc func(
		context.Context,
		int64,
		int64,
		int64,
		domain.AccessPermission,
	) (*domain.DiaryAccess, error)
}

func (m *mockAccessUpdateHandlerService) UpdatePermission(
	ctx context.Context,
	actorID int64,
	diaryID int64,
	targetUserID int64,
	permission domain.AccessPermission,
) (*domain.DiaryAccess, error) {

	return m.updateFunc(
		ctx,
		actorID,
		diaryID,
		targetUserID,
		permission,
	)
}

func TestUpdateAccessPermissionHandler(t *testing.T) {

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
			name:       "upgrade",
			body:       `{"permission":"READ_WRITE"}`,
			wantStatus: 200,
			wantCall:   true,
		},
		{
			name:       "downgrade",
			body:       `{"permission":"READ"}`,
			wantStatus: 200,
			wantCall:   true,
		},
		{
			name:       "unauthenticated",
			unauth:     true,
			wantStatus: 401,
			wantCode:   "UNAUTHORIZED",
		},
		{
			name:       "invalid_diary_id",
			path:       "/diaries/abc/access/17",
			wantStatus: 400,
			wantCode:   "INVALID_DIARY_ID",
		},
		{
			name:       "invalid_target_id",
			path:       "/diaries/42/access/abc",
			wantStatus: 400,
			wantCode:   "INVALID_USER_ID",
		},
		{
			name:       "zero_target_id",
			path:       "/diaries/42/access/0",
			wantStatus: 400,
			wantCode:   "INVALID_USER_ID",
		},
		{
			name:       "negative_target_id",
			path:       "/diaries/42/access/-1",
			wantStatus: 400,
			wantCode:   "INVALID_USER_ID",
		},
		{
			name:       "invalid_permission",
			body:       `{"permission":"ADMIN"}`,
			wantStatus: 400,
			wantCode:   "INVALID_PERMISSION",
		},
		{
			name:       "missing_permission",
			body:       `{}`,
			wantStatus: 400,
			wantCode:   "INVALID_PERMISSION",
		},
		{
			name:       "null_permission",
			body:       `{"permission":null}`,
			wantStatus: 400,
			wantCode:   "INVALID_PERMISSION",
		},
		{
			name:       "lowercase_permission",
			body:       `{"permission":"read"}`,
			wantStatus: 400,
			wantCode:   "INVALID_PERMISSION",
		},
		{
			name:       "wrong_permission_type",
			body:       `{"permission":123}`,
			wantStatus: 400,
			wantCode:   "INVALID_JSON",
		},
		{
			name:       "unknown_field",
			body:       `{"permission":"READ","grantedBy":7}`,
			wantStatus: 400,
			wantCode:   "INVALID_JSON",
		},
		{
			name:       "malformed_json",
			body:       `{"permission":`,
			wantStatus: 400,
			wantCode:   "INVALID_JSON",
		},
		{
			name:       "empty_body",
			wantStatus: 400,
			wantCode:   "INVALID_JSON",
		},
		{
			name:       "null_body",
			body:       `null`,
			wantStatus: 400,
			wantCode:   "INVALID_JSON",
		},
		{
			name:       "multiple_json_objects",
			body:       `{"permission":"READ"} {}`,
			wantStatus: 400,
			wantCode:   "INVALID_JSON",
		},
		{
			name: "oversized_body",
			body: `{"permission":"` +
				strings.Repeat("x", 17*1024) +
				`"}`,
			wantStatus: 413,
			wantCode:   "REQUEST_TOO_LARGE",
		},
		{
			name:       "diary_not_found",
			body:       `{"permission":"READ"}`,
			serviceErr: domain.ErrDiaryNotFound,
			wantStatus: 404,
			wantCode:   "DIARY_NOT_FOUND",
			wantCall:   true,
		},
		{
			name:       "forbidden",
			body:       `{"permission":"READ"}`,
			serviceErr: domain.ErrAccessManagementForbidden,
			wantStatus: 403,
			wantCode:   "ACCESS_MANAGEMENT_FORBIDDEN",
			wantCall:   true,
		},
		{
			name:       "grant_not_found",
			body:       `{"permission":"READ"}`,
			serviceErr: domain.ErrAccessGrantNotFound,
			wantStatus: 404,
			wantCode:   "ACCESS_GRANT_NOT_FOUND",
			wantCall:   true,
		},
		{
			name:       "cannot_modify_owner",
			body:       `{"permission":"READ"}`,
			serviceErr: domain.ErrCannotModifyOwnerAccess,
			wantStatus: 400,
			wantCode:   "CANNOT_MODIFY_OWNER_ACCESS",
			wantCall:   true,
		},
		{
			name:       "database_failure",
			body:       `{"permission":"READ"}`,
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

			var expectedRequest dto.UpdateAccessRequest

			_ = json.Unmarshal(
				[]byte(tt.body),
				&expectedRequest,
			)

			svc := &mockAccessUpdateHandlerService{
				updateFunc: func(
					ctx context.Context,
					actorID int64,
					diaryID int64,
					targetUserID int64,
					permission domain.AccessPermission,
				) (*domain.DiaryAccess, error) {

					called = true

					if actorID != 5 ||
						diaryID != 42 ||
						targetUserID != 17 ||
						string(permission) !=
							expectedRequest.Permission {

						t.Error(
							"incorrect service arguments",
						)
					}

					if tt.serviceErr != nil {
						return nil, tt.serviceErr
					}

					return &domain.DiaryAccess{
						DiaryID:    diaryID,
						UserID:     targetUserID,
						Permission: permission,
						GrantedBy:  actorID,
						CreatedAt:  now.Add(-time.Hour),
						UpdatedAt:  now,
					}, nil
				},
			}

			h := NewAccessUpdateHandler(svc)

			router := chi.NewRouter()

			router.Patch(
				"/diaries/{id}/access/{userId}",
				h.UpdatePermission,
			)

			path := tt.path

			if path == "" {
				path = "/diaries/42/access/17"
			}

			req := httptest.NewRequest(
				http.MethodPatch,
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
						"expected %s, got %s",
						tt.wantCode,
						body.Error.Code,
					)
				}
			}

			if tt.wantStatus == http.StatusOK {

				var body struct {
					Data dto.DiaryAccessResponse `json:"data"`
				}

				if err := json.Unmarshal(
					recorder.Body.Bytes(),
					&body,
				); err != nil {
					t.Fatal(err)
				}

				access := body.Data

				if access.DiaryID != 42 ||
					access.UserID != 17 ||
					access.Permission !=
						expectedRequest.Permission ||
					access.GrantedBy != 5 ||
					!access.CreatedAt.Equal(
						now.Add(-time.Hour),
					) ||
					!access.UpdatedAt.Equal(now) {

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
