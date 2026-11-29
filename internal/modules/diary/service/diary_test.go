package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"diary-api/internal/modules/diary/domain"
)

type mockDiaryWriter struct {
	createFunc func(
		context.Context,
		*domain.Diary,
	) (*domain.Diary, error)
}

func (m *mockDiaryWriter) Create(
	ctx context.Context,
	diary *domain.Diary,
) (*domain.Diary, error) {
	return m.createFunc(ctx, diary)
}

func ptr[T any](value T) *T {
	return &value
}

func TestCreateDiary(t *testing.T) {
	databaseError := errors.New("database failure")

	tests := []struct {
		name            string
		input           CreateDiaryInput
		repoErr         error
		wantErr         error
		wantCreate      bool
		wantName        string
		wantDescription *string
		wantPrivate     bool
	}{
		{
			name: "successful_creation",
			input: CreateDiaryInput{
				OwnerID:     42,
				Name:        "My Diary",
				Description: ptr("Daily memories"),
				IsPrivate:   ptr(true),
			},
			wantCreate:      true,
			wantName:        "My Diary",
			wantDescription: ptr("Daily memories"),
			wantPrivate:     true,
		},
		{
			name: "private_by_default",
			input: CreateDiaryInput{
				OwnerID: 42,
				Name:    "Personal",
			},
			wantCreate:  true,
			wantName:    "Personal",
			wantPrivate: true,
		},
		{
			name: "explicitly_shareable",
			input: CreateDiaryInput{
				OwnerID:   42,
				Name:      "Family Diary",
				IsPrivate: ptr(false),
			},
			wantCreate:  true,
			wantName:    "Family Diary",
			wantPrivate: false,
		},
		{
			name: "trim_whitespace",
			input: CreateDiaryInput{
				OwnerID:     42,
				Name:        "  Travel Diary  ",
				Description: ptr("  Travel memories  "),
			},
			wantCreate:      true,
			wantName:        "Travel Diary",
			wantDescription: ptr("Travel memories"),
			wantPrivate:     true,
		},
		{
			name: "empty_description_becomes_nil",
			input: CreateDiaryInput{
				OwnerID:     42,
				Name:        "My Diary",
				Description: ptr("   "),
			},
			wantCreate:  true,
			wantName:    "My Diary",
			wantPrivate: true,
		},
		{
			name: "invalid_owner",
			input: CreateDiaryInput{
				OwnerID: 0,
				Name:    "My Diary",
			},
			wantErr: domain.ErrInvalidOwner,
		},
		{
			name: "empty_name",
			input: CreateDiaryInput{
				OwnerID: 42,
				Name:    "",
			},
			wantErr: domain.ErrInvalidDiary,
		},
		{
			name: "whitespace_name",
			input: CreateDiaryInput{
				OwnerID: 42,
				Name:    "   ",
			},
			wantErr: domain.ErrInvalidDiary,
		},
		{
			name: "name_too_long",
			input: CreateDiaryInput{
				OwnerID: 42,
				Name:    strings.Repeat("a", 101),
			},
			wantErr: domain.ErrInvalidDiary,
		},
		{
			name: "description_too_long",
			input: CreateDiaryInput{
				OwnerID:     42,
				Name:        "My Diary",
				Description: ptr(strings.Repeat("a", 1001)),
			},
			wantErr: domain.ErrInvalidDiary,
		},
		{
			name: "maximum_valid_lengths",
			input: CreateDiaryInput{
				OwnerID:     42,
				Name:        strings.Repeat("a", 100),
				Description: ptr(strings.Repeat("b", 1000)),
			},
			wantCreate:      true,
			wantName:        strings.Repeat("a", 100),
			wantDescription: ptr(strings.Repeat("b", 1000)),
			wantPrivate:     true,
		},
		{
			name: "unicode_name",
			input: CreateDiaryInput{
				OwnerID: 42,
				Name:    strings.Repeat("é", 100),
			},
			wantCreate:  true,
			wantName:    strings.Repeat("é", 100),
			wantPrivate: true,
		},
		{
			name: "database_failure",
			input: CreateDiaryInput{
				OwnerID: 42,
				Name:    "My Diary",
			},
			repoErr:     databaseError,
			wantErr:     databaseError,
			wantCreate:  true,
			wantName:    "My Diary",
			wantPrivate: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			createCalled := false

			repo := &mockDiaryWriter{
				createFunc: func(
					ctx context.Context,
					diary *domain.Diary,
				) (*domain.Diary, error) {
					createCalled = true

					if diary.OwnerID != tt.input.OwnerID {
						t.Error("incorrect owner ID")
					}

					if diary.Name != tt.wantName {
						t.Errorf(
							"expected name %q, got %q",
							tt.wantName,
							diary.Name,
						)
					}

					if diary.IsPrivate != tt.wantPrivate {
						t.Error("incorrect privacy setting")
					}

					if tt.wantDescription == nil {
						if diary.Description != nil {
							t.Error("expected nil description")
						}
					} else {
						if diary.Description == nil ||
							*diary.Description != *tt.wantDescription {
							t.Error("incorrect description")
						}
					}

					if tt.repoErr != nil {
						return nil, tt.repoErr
					}

					diary.ID = 100

					return diary, nil
				},
			}

			svc := NewDiaryService(repo)

			result, err := svc.Create(
				t.Context(),
				tt.input,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected error %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if createCalled != tt.wantCreate {
				t.Error("unexpected repository call")
			}

			if tt.wantErr != nil {
				if result != nil {
					t.Fatal("expected nil result")
				}

				return
			}

			if result == nil {
				t.Fatal("missing diary result")
			}

			if result.ID != 100 {
				t.Error("incorrect diary ID")
			}

			if result.OwnerID != tt.input.OwnerID {
				t.Error("incorrect result owner")
			}
		})
	}
}
