package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/platform/security"

	"github.com/go-chi/chi/v5"
)

type mockDiaryMutationService struct {
	updateFunc func(
		context.Context,
		int64,
		int64,
		domain.DiaryUpdate,
	) (*domain.Diary, error)

	deleteFunc func(
		context.Context,
		int64,
		int64,
	) error
}

func (m *mockDiaryMutationService) Update(
	ctx context.Context,
	userID int64,
	diaryID int64,
	update domain.DiaryUpdate,
) (*domain.Diary, error) {
	return m.updateFunc(
		ctx,
		userID,
		diaryID,
		update,
	)
}

func (m *mockDiaryMutationService) Delete(
	ctx context.Context,
	userID int64,
	diaryID int64,
) error {
	return m.deleteFunc(ctx, userID, diaryID)
}

func newMutationRequest(
	method string,
	path string,
	body string,
	authenticated bool,
) *http.Request {
	req := httptest.NewRequest(
		method,
		path,
		strings.NewReader(body),
	)

	req.Header.Set(
		"Content-Type",
		"application/json",
	)

	if authenticated {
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

	return req
}

func TestUpdateDiaryHandler(t *testing.T) {
	internalError := errors.New(
		"sensitive database failure",
	)

	tests := []struct {
		name       string
		path       string
		body       string
		unauth     bool
		serviceErr error
		wantStatus int
		wantCode   string
		wantCall   bool
		inspect    func(*testing.T, domain.DiaryUpdate)
	}{
		{
			name:       "update_name",
			body:       `{"name":"New Diary"}`,
			wantStatus: 200,
			wantCall:   true,
			inspect: func(
				t *testing.T,
				update domain.DiaryUpdate,
			) {
				if update.Name == nil ||
					*update.Name != "New Diary" {
					t.Error("incorrect name")
				}

				if update.DescriptionPresent ||
					update.IsPrivate != nil {
					t.Error("omitted fields were populated")
				}
			},
		},
		{
			name:       "clear_description",
			body:       `{"description":null}`,
			wantStatus: 200,
			wantCall:   true,
			inspect: func(
				t *testing.T,
				update domain.DiaryUpdate,
			) {
				if !update.DescriptionPresent ||
					update.Description != nil {
					t.Error("incorrect null handling")
				}
			},
		},
		{
			name:       "set_description",
			body:       `{"description":"New text"}`,
			wantStatus: 200,
			wantCall:   true,
			inspect: func(
				t *testing.T,
				update domain.DiaryUpdate,
			) {
				if !update.DescriptionPresent ||
					update.Description == nil ||
					*update.Description != "New text" {
					t.Error("incorrect description")
				}
			},
		},
		{
			name:       "explicit_false",
			body:       `{"isPrivate":false}`,
			wantStatus: 200,
			wantCall:   true,
			inspect: func(
				t *testing.T,
				update domain.DiaryUpdate,
			) {
				if update.IsPrivate == nil ||
					*update.IsPrivate {
					t.Error("false value was lost")
				}
			},
		},
		{
			name:       "null_name",
			body:       `{"name":null}`,
			wantStatus: 400,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "null_privacy",
			body:       `{"isPrivate":null}`,
			wantStatus: 400,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "empty_update",
			body:       `{}`,
			serviceErr: domain.ErrEmptyDiaryUpdate,
			wantStatus: 400,
			wantCode:   "EMPTY_UPDATE",
			wantCall:   true,
		},
		{
			name:       "unknown_field",
			body:       `{"ownerId":999}`,
			wantStatus: 400,
			wantCode:   "INVALID_JSON",
		},
		{
			name:       "invalid_type",
			body:       `{"isPrivate":"false"}`,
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
			name:       "malformed_json",
			body:       `{"name":`,
			wantStatus: 400,
			wantCode:   "INVALID_JSON",
		},
		{
			name:       "multiple_json_objects",
			body:       `{"name":"A"} {"name":"B"}`,
			wantStatus: 400,
			wantCode:   "INVALID_JSON",
		},
		{
			name: "oversized_body",
			body: `{"name":"` +
				strings.Repeat("a", 17*1024) + `"}`,
			wantStatus: 413,
			wantCode:   "REQUEST_TOO_LARGE",
		},
		{
			name:       "invalid_diary_id",
			path:       "/diaries/abc",
			body:       `{"name":"New Diary"}`,
			wantStatus: 400,
			wantCode:   "INVALID_DIARY_ID",
		},
		{
			name:       "unauthenticated",
			body:       `{"name":"New Diary"}`,
			unauth:     true,
			wantStatus: 401,
			wantCode:   "UNAUTHORIZED",
		},
		{
			name:       "not_found",
			body:       `{"name":"New Diary"}`,
			serviceErr: domain.ErrDiaryNotFound,
			wantStatus: 404,
			wantCode:   "DIARY_NOT_FOUND",
			wantCall:   true,
		},
		{
			name:       "invalid_description",
			body:       `{"description":"text"}`,
			serviceErr: domain.ErrInvalidDiaryDescription,
			wantStatus: 400,
			wantCode:   "VALIDATION_ERROR",
			wantCall:   true,
		},
		{
			name:       "internal_failure",
			body:       `{"name":"New Diary"}`,
			serviceErr: internalError,
			wantStatus: 500,
			wantCode:   "INTERNAL_ERROR",
			wantCall:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false

			svc := &mockDiaryMutationService{
				updateFunc: func(
					ctx context.Context,
					userID int64,
					diaryID int64,
					update domain.DiaryUpdate,
				) (*domain.Diary, error) {
					called = true

					if userID != 42 || diaryID != 100 {
						t.Error("incorrect request IDs")
					}

					if tt.inspect != nil {
						tt.inspect(t, update)
					}

					if tt.serviceErr != nil {
						return nil, tt.serviceErr
					}

					return &domain.Diary{
						ID:      diaryID,
						OwnerID: userID,
						Name:    "New Diary",
					}, nil
				},
			}

			h := NewDiaryMutationHandler(svc)

			router := chi.NewRouter()
			router.Patch("/diaries/{id}", h.Update)

			path := tt.path

			if path == "" {
				path = "/diaries/100"
			}

			req := newMutationRequest(
				http.MethodPatch,
				path,
				tt.body,
				!tt.unauth,
			)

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

			if strings.Contains(
				recorder.Body.String(),
				internalError.Error(),
			) {
				t.Error("internal error leaked")
			}

			if tt.wantCode != "" {
				assertDiaryReadError(
					t,
					recorder,
					tt.wantCode,
				)
			}
		})
	}
}

func TestDeleteDiaryHandler(t *testing.T) {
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
			name:       "successful_deletion",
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
			name:       "invalid_id",
			path:       "/diaries/0",
			wantStatus: 400,
			wantCode:   "INVALID_DIARY_ID",
		},
		{
			name:       "not_found",
			serviceErr: domain.ErrDiaryNotFound,
			wantStatus: 404,
			wantCode:   "DIARY_NOT_FOUND",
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

			svc := &mockDiaryMutationService{
				deleteFunc: func(
					ctx context.Context,
					userID int64,
					diaryID int64,
				) error {
					called = true

					if userID != 42 || diaryID != 100 {
						t.Error("incorrect request IDs")
					}

					return tt.serviceErr
				},
			}

			h := NewDiaryMutationHandler(svc)

			router := chi.NewRouter()
			router.Delete("/diaries/{id}", h.Delete)

			path := tt.path

			if path == "" {
				path = "/diaries/100"
			}

			req := newMutationRequest(
				http.MethodDelete,
				path,
				"",
				!tt.unauth,
			)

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

			if recorder.Code == http.StatusNoContent &&
				recorder.Body.Len() != 0 {
				t.Error("204 response must have no body")
			}

			if tt.wantCode != "" {
				assertDiaryReadError(
					t,
					recorder,
					tt.wantCode,
				)
			}
		})
	}
}
