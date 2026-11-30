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

	"github.com/go-chi/chi/v5"
)

type mockEntryUpdateService struct {
	updateFunc func(
		context.Context,
		int64,
		int64,
		int64,
		domain.UpdateEntryInput,
	) (*domain.DiaryEntry, error)
}

func (m *mockEntryUpdateService) Update(
	ctx context.Context,
	userID int64,
	diaryID int64,
	entryID int64,
	input domain.UpdateEntryInput,
) (*domain.DiaryEntry, error) {
	return m.updateFunc(
		ctx,
		userID,
		diaryID,
		entryID,
		input,
	)
}

func TestParseEntryUpdateRequest(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantErr bool
		check   func(*testing.T, domain.UpdateEntryInput)
	}{
		{
			name: "title_only",
			body: `{"version":1,"title":"New title"}`,
			check: func(t *testing.T, i domain.UpdateEntryInput) {
				if i.Title == nil ||
					*i.Title != "New title" ||
					i.LocationProvided ||
					i.IsPrivate != nil {

					t.Error("incorrect partial update")
				}
			},
		},
		{
			name: "clear_location",
			body: `{"version":1,"location":null}`,
			check: func(t *testing.T, i domain.UpdateEntryInput) {
				if !i.LocationProvided || i.Location != nil {
					t.Error("incorrect null location")
				}
			},
		},
		{
			name: "replace_location",
			body: `{
                "version":1,
                "location":{
                    "latitude":0,
                    "longitude":35
                }
            }`,
			check: func(t *testing.T, i domain.UpdateEntryInput) {
				if !i.LocationProvided ||
					i.Location == nil ||
					i.Location.Latitude != 0 ||
					i.Location.Longitude != 35 {

					t.Error("incorrect location")
				}
			},
		},
		{
			name: "missing_coordinate",
			body: `{
                "version":1,
                "location":{"latitude":40}
            }`,
			wantErr: true,
		},
		{
			name: "null_coordinate",
			body: `{
                "version":1,
                "location":{
                    "latitude":null,
                    "longitude":35
                }
            }`,
			wantErr: true,
		},
		{
			name: "unknown_location_field",
			body: `{
                "version":1,
                "location":{
                    "latitude":40,
                    "longitude":35,
                    "altitude":100
                }
            }`,
			wantErr: true,
		},
		{
			name:    "null_title",
			body:    `{"version":1,"title":null}`,
			wantErr: true,
		},
		{
			name:    "invalid_title_type",
			body:    `{"version":1,"title":123}`,
			wantErr: true,
		},
		{
			name:    "null_description",
			body:    `{"version":1,"description":null}`,
			wantErr: true,
		},
		{
			name:    "invalid_date",
			body:    `{"version":1,"occurredAt":"invalid"}`,
			wantErr: true,
		},
		{
			name: "clear_metadata",
			body: `{"version":1,"keyValues":{}}`,
			check: func(t *testing.T, i domain.UpdateEntryInput) {
				if i.KeyValues == nil ||
					len(*i.KeyValues) != 0 {

					t.Error("incorrect empty metadata")
				}
			},
		},
		{
			name:    "null_metadata",
			body:    `{"version":1,"keyValues":null}`,
			wantErr: true,
		},
		{
			name: "null_metadata_value",
			body: `{
                "version":1,
                "keyValues":{"mood":null}
            }`,
			wantErr: true,
		},
		{
			name: "numeric_metadata_value",
			body: `{
                "version":1,
                "keyValues":{"mood":123}
            }`,
			wantErr: true,
		},
		{
			name: "privacy_false",
			body: `{"version":1,"isPrivate":false}`,
			check: func(t *testing.T, i domain.UpdateEntryInput) {
				if i.IsPrivate == nil || *i.IsPrivate {
					t.Error("false value was lost")
				}
			},
		},
		{
			name:    "null_privacy",
			body:    `{"version":1,"isPrivate":null}`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var request dto.UpdateEntryRequest

			if err := json.Unmarshal(
				[]byte(tt.body),
				&request,
			); err != nil {
				t.Fatal(err)
			}

			input, err := parseEntryUpdateRequest(request)

			if (err != nil) != tt.wantErr {
				t.Fatalf("unexpected error: %v", err)
			}

			if tt.wantErr {
				return
			}

			if input.Version != 1 {
				t.Error("incorrect version")
			}

			if tt.check != nil {
				tt.check(t, input)
			}
		})
	}
}

func TestEntryUpdateHandler(t *testing.T) {
	validBody := `{"version":1,"title":"Updated title"}`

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
			wantStatus: 200,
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
			name:       "invalid_entry_id",
			path:       "/diaries/100/entries/abc",
			body:       validBody,
			wantStatus: 400,
			wantCode:   "INVALID_ENTRY_ID",
		},
		{
			name:       "malformed_json",
			body:       `{"version":`,
			wantStatus: 400,
			wantCode:   "INVALID_JSON",
		},
		{
			name:       "unknown_field",
			body:       `{"version":1,"ownerId":99}`,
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
			name:       "oversized_body",
			body:       strings.Repeat(" ", 513*1024),
			wantStatus: 413,
			wantCode:   "REQUEST_TOO_LARGE",
		},
		{
			name:       "invalid_field",
			body:       `{"version":1,"title":null}`,
			wantStatus: 400,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "validation_failure",
			body:       `{"version":0,"title":"Title"}`,
			serviceErr: domain.ErrInvalidEntryUpdate,
			wantStatus: 400,
			wantCode:   "VALIDATION_ERROR",
			wantCall:   true,
		},
		{
			name:       "not_found",
			body:       validBody,
			serviceErr: domain.ErrEntryNotFound,
			wantStatus: 404,
			wantCode:   "ENTRY_NOT_FOUND",
			wantCall:   true,
		},
		{
			name:       "forbidden",
			body:       validBody,
			serviceErr: domain.ErrEntryUpdateForbidden,
			wantStatus: 403,
			wantCode:   "ENTRY_UPDATE_FORBIDDEN",
			wantCall:   true,
		},
		{
			name:       "version_conflict",
			body:       validBody,
			serviceErr: domain.ErrEntryVersionConflict,
			wantStatus: 409,
			wantCode:   "ENTRY_VERSION_CONFLICT",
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

			svc := &mockEntryUpdateService{
				updateFunc: func(
					ctx context.Context,
					userID int64,
					diaryID int64,
					entryID int64,
					input domain.UpdateEntryInput,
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
						Title:   *input.Title,
						Version: 2,
					}, nil
				},
			}

			h := NewEntryUpdateHandler(svc)

			router := chi.NewRouter()

			router.Patch(
				"/diaries/{id}/entries/{entryId}",
				h.Update,
			)

			path := tt.path

			if path == "" {
				path = "/diaries/100/entries/5"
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

			if tt.wantCode != "" {
				assertDiaryReadError(
					t,
					recorder,
					tt.wantCode,
				)
			}

			if tt.wantStatus == http.StatusOK {
				var result struct {
					Data dto.EntryResponse `json:"data"`
				}

				if err := json.Unmarshal(
					recorder.Body.Bytes(),
					&result,
				); err != nil {

					t.Fatal(err)
				}

				if result.Data.Version != 2 ||
					result.Data.Title != "Updated title" {

					t.Error("incorrect update response")
				}
			}
		})
	}
}
