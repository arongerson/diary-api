package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"diary-api/internal/modules/diary/domain"

	"github.com/go-chi/chi/v5"
)

func TestParseEntryFilter(t *testing.T) {
	tests := []struct {
		name     string
		query    string
		wantPage int32
		wantSize int32
		wantErr  error
	}{
		{
			name:     "defaults",
			wantPage: 1,
			wantSize: 20,
		},
		{
			name:     "custom_pagination",
			query:    "?page=3&size=10",
			wantPage: 3,
			wantSize: 10,
		},
		{
			name:    "zero_page",
			query:   "?page=0",
			wantErr: domain.ErrInvalidEntryPagination,
		},
		{
			name:    "negative_page",
			query:   "?page=-1",
			wantErr: domain.ErrInvalidEntryPagination,
		},
		{
			name:    "invalid_page",
			query:   "?page=abc",
			wantErr: domain.ErrInvalidEntryPagination,
		},
		{
			name:    "overflow",
			query:   "?page=999999999999",
			wantErr: domain.ErrInvalidEntryPagination,
		},
		{
			name:    "invalid_size",
			query:   "?size=101",
			wantErr: domain.ErrInvalidEntryPagination,
		},
		{
			name:    "empty_size",
			query:   "?size=",
			wantErr: domain.ErrInvalidEntryPagination,
		},
		{
			name:    "duplicate_page",
			query:   "?page=1&page=2",
			wantErr: domain.ErrInvalidEntryPagination,
		},
		{
			name:    "invalid_from",
			query:   "?from=not-a-date",
			wantErr: domain.ErrInvalidEntryDateRange,
		},
		{
			name:    "invalid_to",
			query:   "?to=2026-11-30",
			wantErr: domain.ErrInvalidEntryDateRange,
		},
		{
			name:    "duplicate_from",
			query:   "?from=a&from=b",
			wantErr: domain.ErrInvalidEntryDateRange,
		},
		{
			name:     "valid_dates",
			query:    "?from=2026-11-01T00:00:00Z&to=2026-12-01T00:00:00Z",
			wantPage: 1,
			wantSize: 20,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(
				http.MethodGet,
				"/diaries/42/entries"+tt.query,
				nil,
			)

			filter, err := parseEntryFilter(req)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if tt.wantErr != nil {
				return
			}

			if filter.Page != tt.wantPage ||
				filter.Size != tt.wantSize {
				t.Error("incorrect pagination")
			}

			if tt.name == "valid_dates" {
				if filter.From == nil ||
					filter.To == nil {
					t.Fatal("missing date boundaries")
				}

				if filter.From.Month() != time.November ||
					filter.To.Month() != time.December {
					t.Error("incorrect date boundaries")
				}
			}
		})
	}
}

type mockEntryReadService struct {
	getFunc func(
		context.Context,
		int64,
		int64,
		int64,
	) (*domain.DiaryEntry, error)

	listFunc func(
		context.Context,
		int64,
		int64,
		domain.EntryFilter,
	) (*domain.EntryPage, error)
}

func (m *mockEntryReadService) GetByID(
	ctx context.Context,
	userID int64,
	diaryID int64,
	entryID int64,
) (*domain.DiaryEntry, error) {
	return m.getFunc(
		ctx,
		userID,
		diaryID,
		entryID,
	)
}

func (m *mockEntryReadService) List(
	ctx context.Context,
	userID int64,
	diaryID int64,
	filter domain.EntryFilter,
) (*domain.EntryPage, error) {
	return m.listFunc(
		ctx,
		userID,
		diaryID,
		filter,
	)
}

func TestEntryReadHandler(t *testing.T) {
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
			name:       "get_entry",
			path:       "/diaries/100/entries/5",
			wantStatus: 200,
			wantCall:   true,
		},
		{
			name:       "list_entries",
			path:       "/diaries/100/entries",
			wantStatus: 200,
			wantCall:   true,
		},
		{
			name:       "invalid_entry_id",
			path:       "/diaries/100/entries/abc",
			wantStatus: 400,
			wantCode:   "INVALID_ENTRY_ID",
		},
		{
			name:       "invalid_pagination",
			path:       "/diaries/100/entries?size=101",
			wantStatus: 400,
			wantCode:   "INVALID_PAGINATION",
		},
		{
			name:       "invalid_date",
			path:       "/diaries/100/entries?from=abc",
			wantStatus: 400,
			wantCode:   "INVALID_DATE_RANGE",
		},
		{
			name:       "unauthenticated",
			path:       "/diaries/100/entries",
			unauth:     true,
			wantStatus: 401,
			wantCode:   "UNAUTHORIZED",
		},
		{
			name:       "entry_not_found",
			path:       "/diaries/100/entries/5",
			serviceErr: domain.ErrEntryNotFound,
			wantStatus: 404,
			wantCode:   "ENTRY_NOT_FOUND",
			wantCall:   true,
		},
		{
			name:       "diary_not_found",
			path:       "/diaries/100/entries",
			serviceErr: domain.ErrDiaryNotFound,
			wantStatus: 404,
			wantCode:   "DIARY_NOT_FOUND",
			wantCall:   true,
		},
		{
			name:       "database_failure",
			path:       "/diaries/100/entries",
			serviceErr: errors.New("database failure"),
			wantStatus: 500,
			wantCode:   "INTERNAL_ERROR",
			wantCall:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false

			svc := &mockEntryReadService{
				getFunc: func(
					ctx context.Context,
					userID int64,
					diaryID int64,
					entryID int64,
				) (*domain.DiaryEntry, error) {
					called = true

					if userID != 42 ||
						diaryID != 100 ||
						entryID != 5 {
						t.Error("incorrect request IDs")
					}

					if tt.serviceErr != nil {
						return nil, tt.serviceErr
					}

					return &domain.DiaryEntry{
						ID:      5,
						DiaryID: 100,
						OwnerID: 42,
					}, nil
				},

				listFunc: func(
					ctx context.Context,
					userID int64,
					diaryID int64,
					filter domain.EntryFilter,
				) (*domain.EntryPage, error) {
					called = true

					if userID != 42 || diaryID != 100 {
						t.Error("incorrect request IDs")
					}

					if filter.Page != 1 ||
						filter.Size != 20 {
						t.Error("incorrect default filter")
					}

					if tt.serviceErr != nil {
						return nil, tt.serviceErr
					}

					return &domain.EntryPage{
						Page: 1,
						Size: 20,
					}, nil
				},
			}

			handler := NewEntryReadHandler(svc)

			router := chi.NewRouter()

			router.Get(
				"/diaries/{id}/entries",
				handler.List,
			)

			router.Get(
				"/diaries/{id}/entries/{entryId}",
				handler.GetByID,
			)

			req := newMutationRequest(
				http.MethodGet,
				tt.path,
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

			if recorder.Header().Get("Cache-Control") !=
				"no-store" {
				t.Error("missing no-store header")
			}

			if tt.wantCode != "" {
				assertDiaryReadError(
					t,
					recorder,
					tt.wantCode,
				)
			}

			if tt.name == "list_entries" {
				var result struct {
					Data struct {
						Items json.RawMessage `json:"items"`
					} `json:"data"`
				}

				err := json.Unmarshal(
					recorder.Body.Bytes(),
					&result,
				)

				if err != nil {
					t.Fatal(err)
				}

				if string(result.Data.Items) != "[]" {
					t.Error("expected empty JSON array")
				}
			}
		})
	}
}
