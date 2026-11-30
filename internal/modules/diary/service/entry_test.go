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

type mockEntryWriter struct {
	createFunc func(
		context.Context,
		*domain.DiaryEntry,
	) (*domain.DiaryEntry, error)
}

func (m *mockEntryWriter) Create(
	ctx context.Context,
	entry *domain.DiaryEntry,
) (*domain.DiaryEntry, error) {
	return m.createFunc(ctx, entry)
}

func validCreateEntryInput() CreateEntryInput {
	return CreateEntryInput{
		Title:       "  Family memories  ",
		Description: "A wonderful afternoon",
		OccurredAt: time.Date(
			2026, 11, 29,
			14, 30, 0, 0,
			time.FixedZone("EST", -5*3600),
		),
		Location: &domain.Location{
			Latitude:  40.1934,
			Longitude: -85.3864,
		},
		KeyValues: map[string]string{
			"mood": "Happy",
		},
	}
}

func TestCreateEntry(t *testing.T) {
	databaseError := errors.New("database failure")

	tests := []struct {
		name     string
		change   func(*CreateEntryInput)
		userID   int64
		diaryID  int64
		repoErr  error
		wantErr  error
		wantCall bool
	}{
		{
			name:     "successful_creation",
			userID:   7,
			diaryID:  42,
			wantCall: true,
		},
		{
			name:    "explicit_non_private",
			userID:  7,
			diaryID: 42,
			change: func(input *CreateEntryInput) {
				value := false
				input.IsPrivate = &value
			},
			wantCall: true,
		},
		{
			name:    "optional_fields_omitted",
			userID:  7,
			diaryID: 42,
			change: func(input *CreateEntryInput) {
				input.Location = nil
				input.KeyValues = nil
			},
			wantCall: true,
		},
		{
			name:    "zero_coordinates",
			userID:  7,
			diaryID: 42,
			change: func(input *CreateEntryInput) {
				input.Location = &domain.Location{}
			},
			wantCall: true,
		},
		{
			name:    "empty_description",
			userID:  7,
			diaryID: 42,
			change: func(input *CreateEntryInput) {
				input.Description = ""
			},
			wantCall: true,
		},
		{
			name:    "invalid_user",
			diaryID: 42,
			wantErr: domain.ErrInvalidOwner,
		},
		{
			name:    "invalid_diary_id",
			userID:  7,
			wantErr: domain.ErrInvalidDiaryID,
		},
		{
			name:    "blank_title",
			userID:  7,
			diaryID: 42,
			change: func(input *CreateEntryInput) {
				input.Title = "   "
			},
			wantErr: domain.ErrInvalidEntryTitle,
		},
		{
			name:    "title_too_long",
			userID:  7,
			diaryID: 42,
			change: func(input *CreateEntryInput) {
				input.Title = strings.Repeat("a", 101)
			},
			wantErr: domain.ErrInvalidEntryTitle,
		},
		{
			name:    "unicode_title_at_limit",
			userID:  7,
			diaryID: 42,
			change: func(input *CreateEntryInput) {
				input.Title = strings.Repeat("é", 100)
			},
			wantCall: true,
		},
		{
			name:    "description_too_long",
			userID:  7,
			diaryID: 42,
			change: func(input *CreateEntryInput) {
				input.Description = strings.Repeat(
					"a",
					10001,
				)
			},
			wantErr: domain.ErrInvalidEntryDescription,
		},
		{
			name:    "missing_timestamp",
			userID:  7,
			diaryID: 42,
			change: func(input *CreateEntryInput) {
				input.OccurredAt = time.Time{}
			},
			wantErr: domain.ErrInvalidOccurredAt,
		},
		{
			name:    "timestamp_outside_mysql_range",
			userID:  7,
			diaryID: 42,
			change: func(input *CreateEntryInput) {
				input.OccurredAt = time.Date(
					999, 1, 1,
					0, 0, 0, 0,
					time.UTC,
				)
			},
			wantErr: domain.ErrInvalidOccurredAt,
		},
		{
			name:    "invalid_latitude",
			userID:  7,
			diaryID: 42,
			change: func(input *CreateEntryInput) {
				input.Location.Latitude = 91
			},
			wantErr: domain.ErrInvalidLocation,
		},
		{
			name:    "invalid_longitude",
			userID:  7,
			diaryID: 42,
			change: func(input *CreateEntryInput) {
				input.Location.Longitude = -181
			},
			wantErr: domain.ErrInvalidLocation,
		},
		{
			name:    "nan_coordinate",
			userID:  7,
			diaryID: 42,
			change: func(input *CreateEntryInput) {
				input.Location.Latitude = math.NaN()
			},
			wantErr: domain.ErrInvalidLocation,
		},
		{
			name:    "infinite_coordinate",
			userID:  7,
			diaryID: 42,
			change: func(input *CreateEntryInput) {
				input.Location.Longitude = math.Inf(1)
			},
			wantErr: domain.ErrInvalidLocation,
		},
		{
			name:    "blank_metadata_key",
			userID:  7,
			diaryID: 42,
			change: func(input *CreateEntryInput) {
				input.KeyValues[" "] = "value"
			},
			wantErr: domain.ErrInvalidKeyValues,
		},
		{
			name:    "metadata_key_too_long",
			userID:  7,
			diaryID: 42,
			change: func(input *CreateEntryInput) {
				input.KeyValues[strings.Repeat("a", 101)] = "value"
			},
			wantErr: domain.ErrInvalidKeyValues,
		},
		{
			name:    "metadata_value_too_long",
			userID:  7,
			diaryID: 42,
			change: func(input *CreateEntryInput) {
				input.KeyValues["large"] =
					strings.Repeat("a", 1001)
			},
			wantErr: domain.ErrInvalidKeyValues,
		},
		{
			name:    "too_many_metadata_pairs",
			userID:  7,
			diaryID: 42,
			change: func(input *CreateEntryInput) {
				for i := 0; i < 51; i++ {
					input.KeyValues[strings.Repeat("a", i+1)] = "value"
				}
			},
			wantErr: domain.ErrInvalidKeyValues,
		},
		{
			name:     "diary_not_found",
			userID:   7,
			diaryID:  42,
			repoErr:  domain.ErrDiaryNotFound,
			wantErr:  domain.ErrDiaryNotFound,
			wantCall: true,
		},
		{
			name:     "database_failure",
			userID:   7,
			diaryID:  42,
			repoErr:  databaseError,
			wantErr:  databaseError,
			wantCall: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := validCreateEntryInput()

			if tt.change != nil {
				tt.change(&input)
			}

			called := false

			repo := &mockEntryWriter{
				createFunc: func(
					ctx context.Context,
					entry *domain.DiaryEntry,
				) (*domain.DiaryEntry, error) {
					called = true

					if entry.OwnerID != tt.userID ||
						entry.DiaryID != tt.diaryID ||
						entry.UpdatedBy != tt.userID {
						t.Error("incorrect entry ownership")
					}

					if entry.Title != strings.TrimSpace(
						input.Title,
					) {
						t.Error("incorrect title")
					}

					if entry.Description != input.Description {
						t.Error("incorrect description")
					}

					if entry.Version != 1 {
						t.Error("incorrect initial version")
					}

					if entry.OccurredAt.Location() != time.UTC {
						t.Error("timestamp is not UTC")
					}

					if !entry.OccurredAt.Equal(
						input.OccurredAt.UTC().
							Truncate(time.Microsecond),
					) {
						t.Error("incorrect event timestamp")
					}

					expectedPrivate := true

					if input.IsPrivate != nil {
						expectedPrivate = *input.IsPrivate
					}

					if entry.IsPrivate != expectedPrivate {
						t.Error("incorrect privacy setting")
					}

					if entry.KeyValues == nil {
						t.Error("metadata must not be nil")
					}

					if len(entry.KeyValues) != len(input.KeyValues) {
						t.Error("incorrect metadata count")
					}

					for key, value := range input.KeyValues {
						if entry.KeyValues[key] != value {
							t.Error("incorrect metadata value")
						}
					}

					if input.Location == nil {
						if entry.Location != nil {
							t.Error("unexpected location")
						}
					} else if entry.Location == nil ||
						*entry.Location != *input.Location {
						t.Error("incorrect location")
					}

					if tt.repoErr != nil {
						return nil, tt.repoErr
					}

					entry.ID = 100

					return entry, nil
				},
			}

			svc := NewEntryService(repo)

			result, err := svc.Create(
				t.Context(),
				tt.userID,
				tt.diaryID,
				input,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if called != tt.wantCall {
				t.Error("unexpected repository call")
			}

			if tt.wantErr != nil {
				if result != nil {
					t.Error("expected nil result")
				}
				return
			}

			if result == nil {
				t.Fatal("missing created entry")
			}

			if result.ID != 100 {
				t.Error("incorrect entry ID")
			}
		})
	}
}
