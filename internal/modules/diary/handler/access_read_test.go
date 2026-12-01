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

type mockAccessListService struct {
	listFunc func(
		context.Context,
		int64,
		int64,
		int32,
		int32,
	) (*domain.DiaryAccessPage, error)
}

func (m *mockAccessListService) List(
	ctx context.Context,
	actorID int64,
	diaryID int64,
	limit int32,
	offset int32,
) (*domain.DiaryAccessPage, error) {
	return m.listFunc(
		ctx,
		actorID,
		diaryID,
		limit,
		offset,
	)
}

func TestListDiaryCollaboratorsHandler(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		unauth     bool
		empty      bool
		serviceErr error
		wantStatus int
		wantCode   string
		wantCall   bool
		wantLimit  int32
		wantOffset int32
	}{
		{
			name:       "success",
			wantStatus: 200,
			wantCall:   true,
			wantLimit:  20,
		},
		{
			name:       "empty_list",
			empty:      true,
			wantStatus: 200,
			wantCall:   true,
			wantLimit:  20,
		},
		{
			name:       "custom_pagination",
			path:       "/diaries/42/access?limit=5&offset=10",
			wantStatus: 200,
			wantCall:   true,
			wantLimit:  5,
			wantOffset: 10,
		},
		{
			name:       "maximum_limit",
			path:       "/diaries/42/access?limit=100",
			wantStatus: 200,
			wantCall:   true,
			wantLimit:  100,
		},
		{
			name:       "unauthenticated",
			unauth:     true,
			wantStatus: 401,
			wantCode:   "UNAUTHORIZED",
		},
		{
			name:       "invalid_diary_id",
			path:       "/diaries/abc/access",
			wantStatus: 400,
			wantCode:   "INVALID_DIARY_ID",
		},
		{
			name:       "zero_diary_id",
			path:       "/diaries/0/access",
			wantStatus: 400,
			wantCode:   "INVALID_DIARY_ID",
		},
		{
			name:       "zero_limit",
			path:       "/diaries/42/access?limit=0",
			wantStatus: 400,
			wantCode:   "INVALID_PAGINATION",
		},
		{
			name:       "excessive_limit",
			path:       "/diaries/42/access?limit=101",
			wantStatus: 400,
			wantCode:   "INVALID_PAGINATION",
		},
		{
			name:       "invalid_limit",
			path:       "/diaries/42/access?limit=abc",
			wantStatus: 400,
			wantCode:   "INVALID_PAGINATION",
		},
		{
			name:       "negative_offset",
			path:       "/diaries/42/access?offset=-1",
			wantStatus: 400,
			wantCode:   "INVALID_PAGINATION",
		},
		{
			name:       "offset_overflow",
			path:       "/diaries/42/access?offset=2147483648",
			wantStatus: 400,
			wantCode:   "INVALID_PAGINATION",
		},
		{
			name:       "duplicate_limit",
			path:       "/diaries/42/access?limit=5&limit=10",
			wantStatus: 400,
			wantCode:   "INVALID_PAGINATION",
		},
		{
			name:       "duplicate_offset",
			path:       "/diaries/42/access?offset=1&offset=2",
			wantStatus: 400,
			wantCode:   "INVALID_PAGINATION",
		},
		{
			name:       "forbidden",
			serviceErr: domain.ErrAccessManagementForbidden,
			wantStatus: 403,
			wantCode:   "ACCESS_MANAGEMENT_FORBIDDEN",
			wantCall:   true,
			wantLimit:  20,
		},
		{
			name:       "not_found",
			serviceErr: domain.ErrDiaryNotFound,
			wantStatus: 404,
			wantCode:   "DIARY_NOT_FOUND",
			wantCall:   true,
			wantLimit:  20,
		},
		{
			name:       "service_pagination_error",
			serviceErr: domain.ErrInvalidPagination,
			wantStatus: 400,
			wantCode:   "INVALID_PAGINATION",
			wantCall:   true,
			wantLimit:  20,
		},
		{
			name:       "database_failure",
			serviceErr: errors.New("database failure"),
			wantStatus: 500,
			wantCode:   "INTERNAL_ERROR",
			wantCall:   true,
			wantLimit:  20,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			now := time.Now().UTC()

			svc := &mockAccessListService{
				listFunc: func(
					ctx context.Context,
					actorID int64,
					diaryID int64,
					limit int32,
					offset int32,
				) (*domain.DiaryAccessPage, error) {

					called = true

					if actorID != 5 ||
						diaryID != 42 ||
						limit != tt.wantLimit ||
						offset != tt.wantOffset {

						t.Error("incorrect service arguments")
					}

					if tt.serviceErr != nil {
						return nil, tt.serviceErr
					}

					page := &domain.DiaryAccessPage{
						Limit:  limit,
						Offset: offset,
					}

					if !tt.empty {
						page.Items = []*domain.DiaryCollaborator{
							{
								DiaryAccess: domain.DiaryAccess{
									DiaryID:    42,
									UserID:     17,
									Permission: domain.PermissionRead,
									GrantedBy:  5,
									CreatedAt:  now,
									UpdatedAt:  now,
								},
								Username: "john",
							},
						}
					}

					return page, nil
				},
			}

			h := NewAccessReadHandler(svc)

			router := chi.NewRouter()

			router.Get(
				"/diaries/{id}/access",
				h.List,
			)

			path := tt.path

			if path == "" {
				path = "/diaries/42/access"
			}

			req := httptest.NewRequest(
				http.MethodGet,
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
					Data dto.DiaryAccessListResponse `json:"data"`
				}

				if err := json.Unmarshal(
					recorder.Body.Bytes(),
					&body,
				); err != nil {
					t.Fatal(err)
				}

				if body.Data.Items == nil {
					t.Fatal("items must not be null")
				}

				if body.Data.Pagination.Limit != tt.wantLimit ||
					body.Data.Pagination.Offset != tt.wantOffset ||
					body.Data.Pagination.HasMore {

					t.Error("incorrect pagination")
				}

				if tt.empty {
					if len(body.Data.Items) != 0 {
						t.Error("expected empty list")
					}

					return
				}

				if len(body.Data.Items) != 1 {
					t.Fatal("expected one collaborator")
				}

				item := body.Data.Items[0]

				if item.DiaryID != 42 ||
					item.UserID != 17 ||
					item.Username != "john" ||
					item.Permission != "READ" ||
					item.GrantedBy != 5 ||
					!item.CreatedAt.Equal(now) ||
					!item.UpdatedAt.Equal(now) {

					t.Error("incorrect collaborator response")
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
