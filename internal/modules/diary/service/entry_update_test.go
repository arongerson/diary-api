package service

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"diary-api/internal/modules/diary/domain"
)

type mockEntryUpdater struct {
	updateFunc func(
		context.Context,
		int64,
		int64,
		int64,
		domain.UpdateEntryInput,
	) (*domain.DiaryEntry, error)
}

func (m *mockEntryUpdater) Update(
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

func entryUpdatePtr[T any](value T) *T {
	return &value
}

func TestUpdateEntry(t *testing.T) {
	databaseError := errors.New("database failure")

	tests := []struct {
		name    string
		change  func(*domain.UpdateEntryInput)
		repoErr error
		wantErr error
	}{
		{
			name: "success",
		},
		{
			name: "invalid_version",
			change: func(i *domain.UpdateEntryInput) {
				i.Version = 0
			},
			wantErr: domain.ErrInvalidEntryUpdate,
		},
		{
			name: "version_overflow",
			change: func(i *domain.UpdateEntryInput) {
				i.Version = math.MaxInt64
			},
			wantErr: domain.ErrInvalidEntryUpdate,
		},
		{
			name: "no_changes",
			change: func(i *domain.UpdateEntryInput) {
				i.Title = nil
			},
			wantErr: domain.ErrInvalidEntryUpdate,
		},
		{
			name: "blank_title",
			change: func(i *domain.UpdateEntryInput) {
				i.Title = entryUpdatePtr("   ")
			},
			wantErr: domain.ErrInvalidEntryUpdate,
		},
		{
			name: "title_too_long",
			change: func(i *domain.UpdateEntryInput) {
				i.Title = entryUpdatePtr(
					strings.Repeat("a", 101),
				)
			},
			wantErr: domain.ErrInvalidEntryUpdate,
		},
		{
			name: "description_too_long",
			change: func(i *domain.UpdateEntryInput) {
				i.Description = entryUpdatePtr(
					strings.Repeat("a", 10001),
				)
			},
			wantErr: domain.ErrInvalidEntryUpdate,
		},
		{
			name: "clear_description",
			change: func(i *domain.UpdateEntryInput) {
				i.Description = entryUpdatePtr("")
			},
		},
		{
			name: "clear_location",
			change: func(i *domain.UpdateEntryInput) {
				i.LocationProvided = true
				i.Location = nil
			},
		},
		{
			name: "valid_location",
			change: func(i *domain.UpdateEntryInput) {
				i.LocationProvided = true

				i.Location = &domain.EntryLocationUpdate{
					Latitude:  40.19,
					Longitude: -85.38,
				}
			},
		},
		{
			name: "invalid_latitude",
			change: func(i *domain.UpdateEntryInput) {
				i.LocationProvided = true

				i.Location = &domain.EntryLocationUpdate{
					Latitude: 91,
				}
			},
			wantErr: domain.ErrInvalidEntryUpdate,
		},
		{
			name: "invalid_longitude",
			change: func(i *domain.UpdateEntryInput) {
				i.LocationProvided = true

				i.Location = &domain.EntryLocationUpdate{
					Longitude: 181,
				}
			},
			wantErr: domain.ErrInvalidEntryUpdate,
		},
		{
			name: "nan_coordinate",
			change: func(i *domain.UpdateEntryInput) {
				i.LocationProvided = true

				i.Location = &domain.EntryLocationUpdate{
					Latitude: math.NaN(),
				}
			},
			wantErr: domain.ErrInvalidEntryUpdate,
		},
		{
			name: "invalid_location_state",
			change: func(i *domain.UpdateEntryInput) {
				i.LocationProvided = false
				i.Location = &domain.EntryLocationUpdate{}
			},
			wantErr: domain.ErrInvalidEntryUpdate,
		},
		{
			name: "clear_metadata",
			change: func(i *domain.UpdateEntryInput) {
				i.KeyValues = entryUpdatePtr(
					map[string]string{},
				)
			},
		},
		{
			name: "invalid_metadata_key",
			change: func(i *domain.UpdateEntryInput) {
				i.KeyValues = entryUpdatePtr(
					map[string]string{" ": "value"},
				)
			},
			wantErr: domain.ErrInvalidEntryUpdate,
		},
		{
			name: "invalid_metadata_value",
			change: func(i *domain.UpdateEntryInput) {
				i.KeyValues = entryUpdatePtr(
					map[string]string{
						"key": strings.Repeat("a", 1001),
					},
				)
			},
			wantErr: domain.ErrInvalidEntryUpdate,
		},
		{
			name: "invalid_date_precision",
			change: func(i *domain.UpdateEntryInput) {
				value := time.Date(
					2026, 11, 29,
					12, 0, 0, 1,
					time.UTC,
				)

				i.OccurredAt = &value
			},
			wantErr: domain.ErrInvalidEntryUpdate,
		},
		{
			name: "privacy_false",
			change: func(i *domain.UpdateEntryInput) {
				i.IsPrivate = entryUpdatePtr(false)
			},
		},
		{
			name:    "not_found",
			repoErr: domain.ErrEntryNotFound,
			wantErr: domain.ErrEntryNotFound,
		},
		{
			name:    "forbidden",
			repoErr: domain.ErrEntryUpdateForbidden,
			wantErr: domain.ErrEntryUpdateForbidden,
		},
		{
			name:    "version_conflict",
			repoErr: domain.ErrEntryVersionConflict,
			wantErr: domain.ErrEntryVersionConflict,
		},
		{
			name:    "database_failure",
			repoErr: databaseError,
			wantErr: databaseError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := domain.UpdateEntryInput{
				Version: 1,
				Title:   entryUpdatePtr(" Updated title "),
			}

			if tt.change != nil {
				tt.change(&input)
			}

			called := false

			repo := &mockEntryUpdater{
				updateFunc: func(
					ctx context.Context,
					userID int64,
					diaryID int64,
					entryID int64,
					actual domain.UpdateEntryInput,
				) (*domain.DiaryEntry, error) {
					called = true

					if userID != 7 ||
						diaryID != 42 ||
						entryID != 15 {

						t.Error("incorrect request IDs")
					}

					if actual.Title != nil &&
						*actual.Title != "Updated title" {

						t.Error("title was not normalized")
					}

					if actual.Version != input.Version {
						t.Error("incorrect expected version")
					}

					if tt.repoErr != nil {
						return nil, tt.repoErr
					}

					return &domain.DiaryEntry{
						ID:      entryID,
						DiaryID: diaryID,
						OwnerID: userID,
						Version: actual.Version + 1,
					}, nil
				},
			}

			svc := NewEntryUpdateService(repo)

			result, err := svc.Update(
				t.Context(),
				7,
				42,
				15,
				input,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected %v, got %v",
					tt.wantErr,
					err,
				)
			}

			wantCall := tt.wantErr == nil ||
				tt.repoErr != nil

			if called != wantCall {
				t.Error("unexpected repository call")
			}

			if tt.wantErr != nil {
				if result != nil {
					t.Error("expected nil result")
				}

				return
			}

			if result == nil || result.Version != 2 {
				t.Error("incorrect updated entry")
			}
		})
	}
}

func TestUpdateEntryInvalidIDs(t *testing.T) {
	tests := []struct {
		name    string
		userID  int64
		diaryID int64
		entryID int64
		wantErr error
	}{
		{
			"invalid_user",
			0, 42, 15,
			domain.ErrInvalidOwner,
		},
		{
			"invalid_diary",
			7, 0, 15,
			domain.ErrInvalidDiaryID,
		},
		{
			"invalid_entry",
			7, 42, 0,
			domain.ErrInvalidEntryID,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &mockEntryUpdater{
				updateFunc: func(
					context.Context,
					int64,
					int64,
					int64,
					domain.UpdateEntryInput,
				) (*domain.DiaryEntry, error) {

					t.Fatal("repository must not be called")
					return nil, nil
				},
			}

			svc := NewEntryUpdateService(repo)

			result, err := svc.Update(
				t.Context(),
				tt.userID,
				tt.diaryID,
				tt.entryID,
				domain.UpdateEntryInput{
					Version: 1,
					Title:   entryUpdatePtr("Title"),
				},
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if result != nil {
				t.Error("expected nil result")
			}
		})
	}
}
