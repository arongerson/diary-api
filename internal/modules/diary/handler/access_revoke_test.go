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
	"diary-api/internal/platform/security"

	"github.com/go-chi/chi/v5"
)

type mockAccessRevokeHandlerService struct {
	revokeFunc func(
		context.Context,
		int64,
		int64,
		int64,
	) error
}

func (m *mockAccessRevokeHandlerService) Revoke(
	ctx context.Context,
	actorID int64,
	diaryID int64,
	targetUserID int64,
) error {

	return m.revokeFunc(
		ctx,
		actorID,
		diaryID,
		targetUserID,
	)
}

func TestRevokeAccessHandler(t *testing.T) {

	tests := []struct {
		name       string
		path       string
		unauth     bool
		serviceErr error
		wantStatus int
		wantCode   string
		wantCall   bool
	}{
		{
			name:       "successful_revocation",
			wantStatus: 204,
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
			name:       "zero_diary_id",
			path:       "/diaries/0/access/17",
			wantStatus: 400,
			wantCode:   "INVALID_DIARY_ID",
		},
		{
			name:       "negative_diary_id",
			path:       "/diaries/-1/access/17",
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
			name:       "target_id_overflow",
			path:       "/diaries/42/access/9223372036854775808",
			wantStatus: 400,
			wantCode:   "INVALID_USER_ID",
		},
		{
			name:       "diary_not_found",
			serviceErr: domain.ErrDiaryNotFound,
			wantStatus: 404,
			wantCode:   "DIARY_NOT_FOUND",
			wantCall:   true,
		},
		{
			name:       "forbidden",
			serviceErr: domain.ErrAccessManagementForbidden,
			wantStatus: 403,
			wantCode:   "ACCESS_MANAGEMENT_FORBIDDEN",
			wantCall:   true,
		},
		{
			name:       "grant_not_found",
			serviceErr: domain.ErrAccessGrantNotFound,
			wantStatus: 404,
			wantCode:   "ACCESS_GRANT_NOT_FOUND",
			wantCall:   true,
		},
		{
			name:       "cannot_revoke_owner",
			serviceErr: domain.ErrCannotRevokeOwnerAccess,
			wantStatus: 400,
			wantCode:   "CANNOT_REVOKE_OWNER_ACCESS",
			wantCall:   true,
		},
		{
			name:       "database_failure",
			serviceErr: errors.New("database failure"),
			wantStatus: 500,
			wantCode:   "INTERNAL_ERROR",
			wantCall:   true,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			called := false

			svc := &mockAccessRevokeHandlerService{
				revokeFunc: func(
					ctx context.Context,
					actorID int64,
					diaryID int64,
					targetUserID int64,
				) error {

					called = true

					if actorID != 5 ||
						diaryID != 42 ||
						targetUserID != 17 {

						t.Error(
							"incorrect service arguments",
						)
					}

					return tt.serviceErr
				},
			}

			h := NewAccessRevokeHandler(svc)

			router := chi.NewRouter()

			router.Delete(
				"/diaries/{id}/access/{userId}",
				h.Revoke,
			)

			path := tt.path

			if path == "" {
				path = "/diaries/42/access/17"
			}

			req := httptest.NewRequest(
				http.MethodDelete,
				path,
				nil,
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

			if tt.wantStatus == http.StatusNoContent {

				if recorder.Body.Len() != 0 {
					t.Error("204 response must be empty")
				}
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
