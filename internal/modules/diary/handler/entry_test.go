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
	"diary-api/internal/modules/diary/service"

	"github.com/go-chi/chi/v5"
)

type mockEntryService struct {
	createFunc func(
		context.Context,
		int64,
		int64,
		service.CreateEntryInput,
	) (*domain.DiaryEntry, error)
}

func (m *mockEntryService) Create(
	ctx context.Context,
	userID int64,
	diaryID int64,
	input service.CreateEntryInput,
) (*domain.DiaryEntry, error) {
	return m.createFunc(
		ctx,
		userID,
		diaryID,
		input,
	)
}

func TestCreateEntryHandler(t *testing.T) {
	const validBody = `{
        "title":"Test entry",
        "description":"Test description",
        "occurredAt":"2026-11-29T14:30:00-05:00"
    }`

	tests := []struct {
		name       string
		body       string
		path       string
		unauth     bool
		serviceErr error
		wantStatus int
		wantCode   string
		wantCall   bool
	}{
		{
			name:       "successful_creation",
			body:       validBody,
			wantStatus: 201,
			wantCall:   true,
		},
		{
			name: "zero_coordinates",
			body: `{
                "title":"Test entry",
                "description":"",
                "occurredAt":"2026-11-29T14:30:00Z",
                "location":{
                    "latitude":0,
                    "longitude":0
                }
            }`,
			wantStatus: 201,
			wantCall:   true,
		},
		{
			name: "explicit_false",
			body: `{
                "title":"Test entry",
                "description":"",
                "occurredAt":"2026-11-29T14:30:00Z",
                "isPrivate":false
            }`,
			wantStatus: 201,
			wantCall:   true,
		},
		{
			name: "missing_coordinate",
			body: `{
                "title":"Test entry",
                "description":"",
                "occurredAt":"2026-11-29T14:30:00Z",
                "location":{"latitude":10}
            }`,
			wantStatus: 400,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name: "null_metadata_value",
			body: `{
                "title":"Test entry",
                "description":"",
                "occurredAt":"2026-11-29T14:30:00Z",
                "keyValues":{"mood":null}
            }`,
			wantStatus: 400,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name: "numeric_metadata_value",
			body: `{
                "title":"Test entry",
                "description":"",
                "occurredAt":"2026-11-29T14:30:00Z",
                "keyValues":{"rating":5}
            }`,
			wantStatus: 400,
			wantCode:   "INVALID_JSON",
		},
		{
			name: "null_privacy",
			body: `{
                "title":"Test entry",
                "description":"",
                "occurredAt":"2026-11-29T14:30:00Z",
                "isPrivate":null
            }`,
			wantStatus: 400,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name: "missing_description",
			body: `{
                "title":"Test entry",
                "occurredAt":"2026-11-29T14:30:00Z"
            }`,
			wantStatus: 400,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name: "invalid_timestamp",
			body: `{
                "title":"Test entry",
                "description":"",
                "occurredAt":"not-a-date"
            }`,
			wantStatus: 400,
			wantCode:   "INVALID_JSON",
		},
		{
			name:       "owner_injection",
			body:       `{"ownerId":999}`,
			wantStatus: 400,
			wantCode:   "INVALID_JSON",
		},
		{
			name:       "version_injection",
			body:       `{"version":999}`,
			wantStatus: 400,
			wantCode:   "INVALID_JSON",
		},
		{
			name:       "malformed_json",
			body:       `{"title":`,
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
			name:       "null_body",
			body:       `null`,
			wantStatus: 400,
			wantCode:   "INVALID_JSON",
		},
		{
			name: "oversized_body",
			body: `{"description":"` +
				strings.Repeat("a", 513*1024) + `"}`,
			wantStatus: 413,
			wantCode:   "REQUEST_TOO_LARGE",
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
			body:       validBody,
			path:       "/diaries/abc/entries",
			wantStatus: 400,
			wantCode:   "INVALID_DIARY_ID",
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
			name:       "entry_creation_forbidden",
			body:       validBody,
			serviceErr: domain.ErrEntryCreateForbidden,
			wantStatus: 403,
			wantCode:   "ENTRY_CREATE_FORBIDDEN",
			wantCall:   true,
		},
		{
			name:       "invalid_title",
			body:       validBody,
			serviceErr: domain.ErrInvalidEntryTitle,
			wantStatus: 400,
			wantCode:   "VALIDATION_ERROR",
			wantCall:   true,
		},
		{
			name:       "internal_failure",
			body:       validBody,
			serviceErr: errors.New("sensitive database failure"),
			wantStatus: 500,
			wantCode:   "INTERNAL_ERROR",
			wantCall:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false

			svc := &mockEntryService{
				createFunc: func(
					ctx context.Context,
					userID int64,
					diaryID int64,
					input service.CreateEntryInput,
				) (*domain.DiaryEntry, error) {
					called = true

					if userID != 42 || diaryID != 100 {
						t.Error("incorrect request IDs")
					}

					if tt.name == "zero_coordinates" {
						if input.Location == nil ||
							input.Location.Latitude != 0 ||
							input.Location.Longitude != 0 {
							t.Error("zero coordinates lost")
						}
					}

					if tt.name == "explicit_false" {
						if input.IsPrivate == nil ||
							*input.IsPrivate {
							t.Error("false privacy lost")
						}
					}

					if tt.name == "successful_creation" {
						if input.IsPrivate != nil {
							t.Error("omitted privacy populated")
						}
					}

					if tt.serviceErr != nil {
						return nil, tt.serviceErr
					}

					return &domain.DiaryEntry{
						ID:          1,
						DiaryID:     diaryID,
						OwnerID:     userID,
						Title:       input.Title,
						Description: input.Description,
						OccurredAt:  input.OccurredAt.UTC(),
						Location:    input.Location,
						KeyValues:   input.KeyValues,
						Version:     1,
						UpdatedBy:   userID,
					}, nil
				},
			}

			h := NewEntryHandler(svc)

			router := chi.NewRouter()

			router.Post(
				"/diaries/{id}/entries",
				h.Create,
			)

			path := tt.path

			if path == "" {
				path = "/diaries/100/entries"
			}

			req := newMutationRequest(
				http.MethodPost,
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
				"sensitive database failure",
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

			if recorder.Code == http.StatusCreated {
				var result struct {
					Data struct {
						ID      int64 `json:"id"`
						DiaryID int64 `json:"diaryId"`
						OwnerID int64 `json:"ownerId"`
						Version int64 `json:"version"`
					} `json:"data"`
				}

				if err := json.Unmarshal(
					recorder.Body.Bytes(),
					&result,
				); err != nil {
					t.Fatal(err)
				}

				if result.Data.ID != 1 ||
					result.Data.DiaryID != 100 ||
					result.Data.OwnerID != 42 ||
					result.Data.Version != 1 {
					t.Error("incorrect response")
				}
			}
		})
	}
}
