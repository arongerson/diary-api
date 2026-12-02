package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"diary-api/internal/modules/diary/authorization"
	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/dto"
	"diary-api/internal/platform/security"
)

type mockDiaryDiscoveryService struct {
	listFunc func(
		ctx context.Context,
		userID int64,
		criteria domain.DiaryDiscoveryCriteria,
	) (*domain.DiaryPage, error)
}

func (m *mockDiaryDiscoveryService) List(
	ctx context.Context,
	userID int64,
	criteria domain.DiaryDiscoveryCriteria,
) (*domain.DiaryPage, error) {

	return m.listFunc(ctx, userID, criteria)
}

func newDiaryDiscoveryRequest(
	query string,
	authenticated bool,
) *http.Request {

	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/diaries",
		nil,
	)

	request.URL.RawQuery = query

	if authenticated {
		ctx := security.WithIdentity(
			request.Context(),
			security.AuthenticatedIdentity{
				UserID:    42,
				SessionID: 7,
			},
		)

		request = request.WithContext(ctx)
	}

	return request
}

func TestDiaryDiscoveryHandlerList(t *testing.T) {

	now := time.Date(
		2026, 12, 2,
		12, 0, 0, 0,
		time.UTC,
	)

	description := "A shared family diary"

	ownerDiary := &domain.Diary{
		ID:                  3,
		Name:                "Personal Diary",
		OwnerID:             42,
		IsPrivate:           true,
		EffectivePermission: authorization.PermissionOwner,
		CreatedAt:           now,
		UpdatedAt:           now,
	}

	writerDiary := &domain.Diary{
		ID:                  2,
		Name:                "Family Diary",
		Description:         &description,
		OwnerID:             15,
		IsPrivate:           false,
		EffectivePermission: authorization.PermissionReadWrite,
		CreatedAt:           now,
		UpdatedAt:           now,
	}

	readerDiary := &domain.Diary{
		ID:                  1,
		Name:                "Travel Diary",
		OwnerID:             27,
		IsPrivate:           false,
		EffectivePermission: authorization.PermissionRead,
		CreatedAt:           now,
		UpdatedAt:           now,
	}

	tests := []struct {
		name     string
		query    string
		criteria domain.DiaryDiscoveryCriteria
		items    []*domain.Diary
		hasMore  bool
	}{
		{
			name: "default_discovery",
			criteria: domain.DiaryDiscoveryCriteria{
				Scope: domain.DiaryScopeAll,
				Limit: 20,
			},
			items: []*domain.Diary{
				ownerDiary,
				writerDiary,
				readerDiary,
			},
		},
		{
			name:  "owned_diaries",
			query: "scope=owned",
			criteria: domain.DiaryDiscoveryCriteria{
				Scope: domain.DiaryScopeOwned,
				Limit: 20,
			},
			items: []*domain.Diary{
				ownerDiary,
			},
		},
		{
			name:  "shared_diaries",
			query: "scope=shared",
			criteria: domain.DiaryDiscoveryCriteria{
				Scope: domain.DiaryScopeShared,
				Limit: 20,
			},
			items: []*domain.Diary{
				writerDiary,
				readerDiary,
			},
		},
		{
			name:  "owner_permission",
			query: "permission=OWNER",
			criteria: domain.DiaryDiscoveryCriteria{
				Scope:      domain.DiaryScopeAll,
				Permission: authorization.PermissionOwner,
				Limit:      20,
			},
			items: []*domain.Diary{
				ownerDiary,
			},
		},
		{
			name:  "read_permission",
			query: "permission=READ",
			criteria: domain.DiaryDiscoveryCriteria{
				Scope:      domain.DiaryScopeAll,
				Permission: authorization.PermissionRead,
				Limit:      20,
			},
			items: []*domain.Diary{
				readerDiary,
			},
		},
		{
			name:  "combined_filters",
			query: "scope=shared&permission=READ_WRITE",
			criteria: domain.DiaryDiscoveryCriteria{
				Scope:      domain.DiaryScopeShared,
				Permission: authorization.PermissionReadWrite,
				Limit:      20,
			},
			items: []*domain.Diary{
				writerDiary,
			},
		},
		{
			name:  "pagination_has_more",
			query: "scope=shared&limit=1&offset=0",
			criteria: domain.DiaryDiscoveryCriteria{
				Scope: domain.DiaryScopeShared,
				Limit: 1,
			},
			items: []*domain.Diary{
				writerDiary,
			},
			hasMore: true,
		},
		{
			name:  "pagination_last_page",
			query: "scope=shared&limit=1&offset=1",
			criteria: domain.DiaryDiscoveryCriteria{
				Scope:  domain.DiaryScopeShared,
				Limit:  1,
				Offset: 1,
			},
			items: []*domain.Diary{
				readerDiary,
			},
		},
		{
			name:  "empty_results",
			query: "scope=shared",
			criteria: domain.DiaryDiscoveryCriteria{
				Scope: domain.DiaryScopeShared,
				Limit: 20,
			},
			items: nil,
		},
		{
			name:  "incompatible_filters",
			query: "scope=owned&permission=READ",
			criteria: domain.DiaryDiscoveryCriteria{
				Scope:      domain.DiaryScopeOwned,
				Permission: authorization.PermissionRead,
				Limit:      20,
			},
			items: nil,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			callCount := 0

			mockService := &mockDiaryDiscoveryService{
				listFunc: func(
					ctx context.Context,
					userID int64,
					criteria domain.DiaryDiscoveryCriteria,
				) (*domain.DiaryPage, error) {

					callCount++

					if userID != 42 {
						t.Errorf(
							"expected user ID 42, got %d",
							userID,
						)
					}

					if criteria != tt.criteria {
						t.Errorf(
							"expected criteria %+v, got %+v",
							tt.criteria,
							criteria,
						)
					}

					return &domain.DiaryPage{
						Items:   tt.items,
						Limit:   tt.criteria.Limit,
						Offset:  tt.criteria.Offset,
						HasMore: tt.hasMore,
					}, nil
				},
			}

			discoveryHandler :=
				NewDiaryDiscoveryHandler(mockService)

			request := newDiaryDiscoveryRequest(
				tt.query,
				true,
			)

			recorder := httptest.NewRecorder()

			discoveryHandler.List(recorder, request)

			if recorder.Code != http.StatusOK {
				t.Fatalf(
					"expected status 200, got %d: %s",
					recorder.Code,
					recorder.Body.String(),
				)
			}

			if callCount != 1 {
				t.Errorf(
					"expected one service call, got %d",
					callCount,
				)
			}

			if got := recorder.Header().Get(
				"Cache-Control",
			); got != "no-store" {
				t.Errorf(
					"expected Cache-Control no-store, got %q",
					got,
				)
			}

			var result struct {
				Data dto.DiaryListResponse `json:"data"`
			}

			if err := json.Unmarshal(
				recorder.Body.Bytes(),
				&result,
			); err != nil {
				t.Fatalf(
					"decode response: %v",
					err,
				)
			}

			if result.Data.Items == nil {
				t.Fatal("items must be an array, not null")
			}

			if len(result.Data.Items) != len(tt.items) {
				t.Fatalf(
					"expected %d items, got %d",
					len(tt.items),
					len(result.Data.Items),
				)
			}

			for i, expected := range tt.items {

				actual := result.Data.Items[i]

				if actual.ID != expected.ID {
					t.Errorf(
						"expected diary ID %d, got %d",
						expected.ID,
						actual.ID,
					)
				}

				if actual.Name != expected.Name {
					t.Errorf(
						"expected name %q, got %q",
						expected.Name,
						actual.Name,
					)
				}

				if actual.OwnerID != expected.OwnerID {
					t.Errorf(
						"expected owner ID %d, got %d",
						expected.OwnerID,
						actual.OwnerID,
					)
				}

				if actual.IsPrivate != expected.IsPrivate {
					t.Error("incorrect privacy value")
				}

				if actual.EffectivePermission !=
					string(expected.EffectivePermission) {

					t.Errorf(
						"expected permission %s, got %s",
						expected.EffectivePermission,
						actual.EffectivePermission,
					)
				}

				if !reflect.DeepEqual(
					actual.Description,
					expected.Description,
				) {
					t.Error("incorrect description")
				}

				if !actual.CreatedAt.Equal(
					expected.CreatedAt,
				) {
					t.Error("incorrect creation timestamp")
				}

				if !actual.UpdatedAt.Equal(
					expected.UpdatedAt,
				) {
					t.Error("incorrect update timestamp")
				}
			}

			pagination := result.Data.Pagination

			if pagination.Limit != tt.criteria.Limit {
				t.Errorf(
					"expected limit %d, got %d",
					tt.criteria.Limit,
					pagination.Limit,
				)
			}

			if pagination.Offset != tt.criteria.Offset {
				t.Errorf(
					"expected offset %d, got %d",
					tt.criteria.Offset,
					pagination.Offset,
				)
			}

			if pagination.HasMore != tt.hasMore {
				t.Errorf(
					"expected hasMore=%t, got %t",
					tt.hasMore,
					pagination.HasMore,
				)
			}
		})
	}
}

func TestDiaryDiscoveryHandlerErrors(t *testing.T) {

	databaseError := errors.New(
		"database connection unavailable",
	)

	tests := []struct {
		name          string
		query         string
		authenticated bool
		serviceErr    error
		wantStatus    int
		wantCode      string
		wantCall      bool
	}{
		{
			name:       "unauthenticated",
			wantStatus: http.StatusUnauthorized,
			wantCode:   "UNAUTHORIZED",
		},
		{
			name:       "authentication_precedes_validation",
			query:      "scope=invalid",
			wantStatus: http.StatusUnauthorized,
			wantCode:   "UNAUTHORIZED",
		},
		{
			name:          "invalid_scope",
			query:         "scope=public",
			authenticated: true,
			wantStatus:    http.StatusBadRequest,
			wantCode:      "INVALID_DIARY_SCOPE",
		},
		{
			name:          "empty_scope",
			query:         "scope=",
			authenticated: true,
			wantStatus:    http.StatusBadRequest,
			wantCode:      "INVALID_DIARY_SCOPE",
		},
		{
			name:          "duplicate_scope",
			query:         "scope=owned&scope=shared",
			authenticated: true,
			wantStatus:    http.StatusBadRequest,
			wantCode:      "INVALID_DIARY_SCOPE",
		},
		{
			name:          "invalid_permission",
			query:         "permission=ADMIN",
			authenticated: true,
			wantStatus:    http.StatusBadRequest,
			wantCode:      "INVALID_DIARY_PERMISSION",
		},
		{
			name:          "empty_permission",
			query:         "permission=",
			authenticated: true,
			wantStatus:    http.StatusBadRequest,
			wantCode:      "INVALID_DIARY_PERMISSION",
		},
		{
			name:          "duplicate_permission",
			query:         "permission=READ&permission=OWNER",
			authenticated: true,
			wantStatus:    http.StatusBadRequest,
			wantCode:      "INVALID_DIARY_PERMISSION",
		},
		{
			name:          "invalid_limit",
			query:         "limit=101",
			authenticated: true,
			wantStatus:    http.StatusBadRequest,
			wantCode:      "INVALID_PAGINATION",
		},
		{
			name:          "invalid_offset",
			query:         "offset=-1",
			authenticated: true,
			wantStatus:    http.StatusBadRequest,
			wantCode:      "INVALID_PAGINATION",
		},
		{
			name:          "malformed_query",
			query:         "scope=%ZZ",
			authenticated: true,
			wantStatus:    http.StatusBadRequest,
			wantCode:      "INVALID_QUERY",
		},
		{
			name:          "service_validation_failure",
			authenticated: true,
			serviceErr:    domain.ErrInvalidDiaryScope,
			wantStatus:    http.StatusBadRequest,
			wantCode:      "INVALID_DIARY_SCOPE",
			wantCall:      true,
		},
		{
			name:          "service_permission_failure",
			authenticated: true,
			serviceErr:    domain.ErrInvalidDiaryPermission,
			wantStatus:    http.StatusBadRequest,
			wantCode:      "INVALID_DIARY_PERMISSION",
			wantCall:      true,
		},
		{
			name:          "database_failure",
			authenticated: true,
			serviceErr:    databaseError,
			wantStatus:    http.StatusInternalServerError,
			wantCode:      "INTERNAL_ERROR",
			wantCall:      true,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			callCount := 0

			mockService := &mockDiaryDiscoveryService{
				listFunc: func(
					ctx context.Context,
					userID int64,
					criteria domain.DiaryDiscoveryCriteria,
				) (*domain.DiaryPage, error) {

					callCount++

					return nil, tt.serviceErr
				},
			}

			discoveryHandler :=
				NewDiaryDiscoveryHandler(mockService)

			request := newDiaryDiscoveryRequest(
				tt.query,
				tt.authenticated,
			)

			recorder := httptest.NewRecorder()

			discoveryHandler.List(recorder, request)

			if recorder.Code != tt.wantStatus {
				t.Fatalf(
					"expected status %d, got %d: %s",
					tt.wantStatus,
					recorder.Code,
					recorder.Body.String(),
				)
			}

			expectedCalls := 0

			if tt.wantCall {
				expectedCalls = 1
			}

			if callCount != expectedCalls {
				t.Errorf(
					"expected %d service calls, got %d",
					expectedCalls,
					callCount,
				)
			}

			var result struct {
				Error struct {
					Code    string `json:"code"`
					Message string `json:"message"`
				} `json:"error"`
			}

			if err := json.Unmarshal(
				recorder.Body.Bytes(),
				&result,
			); err != nil {
				t.Fatalf(
					"decode error response: %v",
					err,
				)
			}

			if result.Error.Code != tt.wantCode {
				t.Errorf(
					"expected error code %s, got %s",
					tt.wantCode,
					result.Error.Code,
				)
			}

			if result.Error.Message == "" {
				t.Error("expected non-empty error message")
			}

			if recorder.Header().Get(
				"Cache-Control",
			) != "no-store" {
				t.Error("expected Cache-Control no-store")
			}

			if tt.wantStatus == http.StatusUnauthorized {

				if recorder.Header().Get(
					"WWW-Authenticate",
				) == "" {
					t.Error("missing WWW-Authenticate header")
				}
			}

			if tt.wantStatus ==
				http.StatusInternalServerError {

				if result.Error.Message !=
					"An unexpected error occurred" {

					t.Errorf(
						"unexpected internal error message: %q",
						result.Error.Message,
					)
				}
			}
		})
	}
}
