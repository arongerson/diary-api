package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"diary-api/internal/modules/diary/domain"

	"github.com/go-chi/chi/v5"
)

type mockEntryDeleteService struct {
	deleteFunc func(
		context.Context,
		int64,
		int64,
		int64,
		int64,
	) error
}

func (m *mockEntryDeleteService) Delete(
	ctx context.Context,
	userID int64,
	diaryID int64,
	entryID int64,
	version int64,
) error {
	return m.deleteFunc(
		ctx,
		userID,
		diaryID,
		entryID,
		version,
	)
}

func TestParseEntryDeleteVersion(t *testing.T) {
	tests := []struct {
		name    string
		query   string
		version int64
		wantErr bool
	}{
		{"valid", "version=2", 2, false},
		{"missing", "", 0, true},
		{"empty", "version=", 0, true},
		{"zero", "version=0", 0, true},
		{"negative", "version=-1", 0, true},
		{"text", "version=abc", 0, true},
		{"decimal", "version=2.5", 0, true},
		{"duplicate", "version=2&version=3", 0, true},
		{"duplicate_same", "version=2&version=2", 0, true},
		{
			"overflow",
			"version=9223372036854775808",
			0,
			true,
		},
		{"invalid_encoding", "version=%ZZ", 0, true},
		{"other_parameter", "version=2&x=1", 2, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			version, err :=
				parseEntryDeleteVersion(tt.query)

			if tt.wantErr {
				if !errors.Is(
					err,
					domain.ErrInvalidEntryDelete,
				) {
					t.Fatalf(
						"expected invalid deletion error, got %v",
						err,
					)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if version != tt.version {
				t.Errorf(
					"expected version %d, got %d",
					tt.version,
					version,
				)
			}
		})
	}
}

func TestEntryDeleteHandler(t *testing.T) {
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
			name:       "success",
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
			name:       "invalid_entry_id",
			path:       "/diaries/100/entries/abc?version=2",
			wantStatus: 400,
		},
		{
			name:       "missing_version",
			path:       "/diaries/100/entries/5",
			wantStatus: 400,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "invalid_version",
			path:       "/diaries/100/entries/5?version=abc",
			wantStatus: 400,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "duplicate_version",
			path:       "/diaries/100/entries/5?version=2&version=3",
			wantStatus: 400,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "not_found",
			serviceErr: domain.ErrEntryNotFound,
			wantStatus: 404,
			wantCode:   "ENTRY_NOT_FOUND",
			wantCall:   true,
		},
		{
			name:       "forbidden",
			serviceErr: domain.ErrEntryDeleteForbidden,
			wantStatus: 403,
			wantCode:   "ENTRY_DELETE_FORBIDDEN",
			wantCall:   true,
		},
		{
			name:       "version_conflict",
			serviceErr: domain.ErrEntryVersionConflict,
			wantStatus: 409,
			wantCode:   "ENTRY_VERSION_CONFLICT",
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

			svc := &mockEntryDeleteService{
				deleteFunc: func(
					ctx context.Context,
					userID int64,
					diaryID int64,
					entryID int64,
					version int64,
				) error {
					called = true

					if userID != 42 ||
						diaryID != 100 ||
						entryID != 5 ||
						version != 2 {

						t.Error(
							"incorrect service arguments",
						)
					}

					return tt.serviceErr
				},
			}

			handler := NewEntryDeleteHandler(svc)

			router := chi.NewRouter()

			router.Delete(
				"/diaries/{id}/entries/{entryId}",
				handler.Delete,
			)

			path := tt.path

			if path == "" {
				path = "/diaries/100/entries/5?version=2"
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

			if tt.wantStatus == http.StatusNoContent {
				if recorder.Body.Len() != 0 {
					t.Error("204 response must have no body")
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
