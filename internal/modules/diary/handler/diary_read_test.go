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
	"diary-api/internal/platform/security"

	"github.com/go-chi/chi/v5"
)

type mockDiaryReadService struct {
	getFunc func(
		context.Context,
		int64,
		int64,
	) (*domain.Diary, error)

	listFunc func(
		context.Context,
		int64,
		int32,
		int32,
	) (*domain.DiaryPage, error)
}

func (m *mockDiaryReadService) GetByID(
	ctx context.Context,
	userID int64,
	diaryID int64,
) (*domain.Diary, error) {
	return m.getFunc(ctx, userID, diaryID)
}

func (m *mockDiaryReadService) List(
	ctx context.Context,
	userID int64,
	limit int32,
	offset int32,
) (*domain.DiaryPage, error) {
	return m.listFunc(ctx, userID, limit, offset)
}

func newDiaryReadHandlerRequest(
	path string,
	authenticated bool,
) *http.Request {
	req := httptest.NewRequest(
		http.MethodGet,
		path,
		nil,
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

func assertDiaryReadError(
	t *testing.T,
	recorder *httptest.ResponseRecorder,
	expectedCode string,
) {
	t.Helper()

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

	if body.Error.Code != expectedCode {
		t.Errorf(
			"expected code %q, got %q",
			expectedCode,
			body.Error.Code,
		)
	}
}

func TestGetDiaryHandler(t *testing.T) {
	internalError := errors.New(
		"sensitive database failure",
	)

	tests := []struct {
		name          string
		path          string
		authenticated bool
		serviceErr    error
		wantStatus    int
		wantCode      string
		wantCall      bool
	}{
		{
			name:          "success",
			path:          "/diaries/100",
			authenticated: true,
			wantStatus:    200,
			wantCall:      true,
		},
		{
			name:       "unauthenticated",
			path:       "/diaries/100",
			wantStatus: 401,
			wantCode:   "UNAUTHORIZED",
		},
		{
			name:          "invalid_id",
			path:          "/diaries/abc",
			authenticated: true,
			wantStatus:    400,
			wantCode:      "INVALID_DIARY_ID",
		},
		{
			name:          "zero_id",
			path:          "/diaries/0",
			authenticated: true,
			wantStatus:    400,
			wantCode:      "INVALID_DIARY_ID",
		},
		{
			name:          "negative_id",
			path:          "/diaries/-1",
			authenticated: true,
			wantStatus:    400,
			wantCode:      "INVALID_DIARY_ID",
		},
		{
			name:          "overflow_id",
			path:          "/diaries/9223372036854775808",
			authenticated: true,
			wantStatus:    400,
			wantCode:      "INVALID_DIARY_ID",
		},
		{
			name:          "not_found",
			path:          "/diaries/100",
			authenticated: true,
			serviceErr:    domain.ErrDiaryNotFound,
			wantStatus:    404,
			wantCode:      "DIARY_NOT_FOUND",
			wantCall:      true,
		},
		{
			name:          "internal_failure",
			path:          "/diaries/100",
			authenticated: true,
			serviceErr:    internalError,
			wantStatus:    500,
			wantCode:      "INTERNAL_ERROR",
			wantCall:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false

			svc := &mockDiaryReadService{
				getFunc: func(
					ctx context.Context,
					userID int64,
					diaryID int64,
				) (*domain.Diary, error) {
					called = true

					if userID != 42 || diaryID != 100 {
						t.Error("incorrect request identity")
					}

					if tt.serviceErr != nil {
						return nil, tt.serviceErr
					}

					return &domain.Diary{
						ID:        100,
						OwnerID:   42,
						Name:      "My Diary",
						IsPrivate: true,
					}, nil
				},
			}

			h := NewDiaryReadHandler(svc)

			router := chi.NewRouter()
			router.Get("/diaries/{id}", h.GetByID)

			req := newDiaryReadHandlerRequest(
				tt.path,
				tt.authenticated,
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

			if body.Data.ID != 100 ||
				body.Data.OwnerID != 42 {
				t.Error("incorrect response diary")
			}
		})
	}
}

func TestListDiaryHandler(t *testing.T) {
	internalError := errors.New(
		"sensitive database failure",
	)

	tests := []struct {
		name          string
		query         string
		authenticated bool
		serviceErr    error
		wantStatus    int
		wantCode      string
		wantCall      bool
		wantLimit     int32
		wantOffset    int32
	}{
		{
			name:          "default_pagination",
			authenticated: true,
			wantStatus:    200,
			wantCall:      true,
			wantLimit:     20,
		},
		{
			name:          "custom_pagination",
			query:         "?limit=5&offset=10",
			authenticated: true,
			wantStatus:    200,
			wantCall:      true,
			wantLimit:     5,
			wantOffset:    10,
		},
		{
			name:          "maximum_limit",
			query:         "?limit=100",
			authenticated: true,
			wantStatus:    200,
			wantCall:      true,
			wantLimit:     100,
		},
		{
			name:       "unauthenticated",
			wantStatus: 401,
			wantCode:   "UNAUTHORIZED",
		},
		{
			name:          "zero_limit",
			query:         "?limit=0",
			authenticated: true,
			wantStatus:    400,
			wantCode:      "INVALID_PAGINATION",
		},
		{
			name:          "excessive_limit",
			query:         "?limit=101",
			authenticated: true,
			wantStatus:    400,
			wantCode:      "INVALID_PAGINATION",
		},
		{
			name:          "negative_offset",
			query:         "?offset=-1",
			authenticated: true,
			wantStatus:    400,
			wantCode:      "INVALID_PAGINATION",
		},
		{
			name:          "invalid_limit",
			query:         "?limit=abc",
			authenticated: true,
			wantStatus:    400,
			wantCode:      "INVALID_PAGINATION",
		},
		{
			name:          "overflow_offset",
			query:         "?offset=2147483648",
			authenticated: true,
			wantStatus:    400,
			wantCode:      "INVALID_PAGINATION",
		},
		{
			name:          "duplicate_limit",
			query:         "?limit=5&limit=10",
			authenticated: true,
			wantStatus:    400,
			wantCode:      "INVALID_PAGINATION",
		},
		{
			name:          "empty_limit",
			query:         "?limit=",
			authenticated: true,
			wantStatus:    400,
			wantCode:      "INVALID_PAGINATION",
		},
		{
			name:          "internal_failure",
			authenticated: true,
			serviceErr:    internalError,
			wantStatus:    500,
			wantCode:      "INTERNAL_ERROR",
			wantCall:      true,
			wantLimit:     20,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false

			svc := &mockDiaryReadService{
				listFunc: func(
					ctx context.Context,
					userID int64,
					limit int32,
					offset int32,
				) (*domain.DiaryPage, error) {
					called = true

					if userID != 42 {
						t.Error("incorrect user ID")
					}

					if limit != tt.wantLimit {
						t.Error("incorrect limit")
					}

					if offset != tt.wantOffset {
						t.Error("incorrect offset")
					}

					if tt.serviceErr != nil {
						return nil, tt.serviceErr
					}

					return &domain.DiaryPage{
						Items:   nil,
						Limit:   limit,
						Offset:  offset,
						HasMore: false,
					}, nil
				},
			}

			h := NewDiaryReadHandler(svc)

			req := newDiaryReadHandlerRequest(
				"/diaries"+tt.query,
				tt.authenticated,
			)

			recorder := httptest.NewRecorder()
			h.List(recorder, req)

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
				return
			}

			var body struct {
				Data dto.DiaryListResponse `json:"data"`
			}

			if err := json.Unmarshal(
				recorder.Body.Bytes(),
				&body,
			); err != nil {
				t.Fatal(err)
			}

			if body.Data.Items == nil {
				t.Fatal("items must be an empty array")
			}

			if len(body.Data.Items) != 0 {
				t.Error("expected empty items")
			}

			if body.Data.Pagination.Limit !=
				tt.wantLimit {
				t.Error("incorrect response limit")
			}

			if body.Data.Pagination.Offset !=
				tt.wantOffset {
				t.Error("incorrect response offset")
			}

			if body.Data.Pagination.HasMore {
				t.Error("unexpected additional page")
			}
		})
	}
}
