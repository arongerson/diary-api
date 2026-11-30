package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"diary-api/internal/modules/diary/domain"
)

type mockDiaryMutator struct {
	updateFunc func(
		context.Context,
		int64,
		int64,
		domain.DiaryUpdate,
	) (*domain.Diary, error)

	deleteFunc func(
		context.Context,
		int64,
		int64,
	) error
}

func (m *mockDiaryMutator) UpdateOwned(
	ctx context.Context,
	userID int64,
	diaryID int64,
	update domain.DiaryUpdate,
) (*domain.Diary, error) {
	return m.updateFunc(
		ctx,
		userID,
		diaryID,
		update,
	)
}

func (m *mockDiaryMutator) SoftDeleteOwned(
	ctx context.Context,
	userID int64,
	diaryID int64,
) error {
	return m.deleteFunc(ctx, userID, diaryID)
}

func mutationPtr[T any](value T) *T {
	return &value
}

func TestUpdateDiary(t *testing.T) {
	databaseError := errors.New("database failure")

	tests := []struct {
		name     string
		userID   int64
		diaryID  int64
		update   domain.DiaryUpdate
		repoErr  error
		wantErr  error
		wantCall bool
	}{
		{
			name:    "update_name",
			userID:  42,
			diaryID: 100,
			update: domain.DiaryUpdate{
				Name: mutationPtr("  New Diary  "),
			},
			wantCall: true,
		},
		{
			name:    "clear_description",
			userID:  42,
			diaryID: 100,
			update: domain.DiaryUpdate{
				DescriptionPresent: true,
			},
			wantCall: true,
		},
		{
			name:    "update_description",
			userID:  42,
			diaryID: 100,
			update: domain.DiaryUpdate{
				DescriptionPresent: true,
				Description:        mutationPtr("New description"),
			},
			wantCall: true,
		},
		{
			name:    "set_private_false",
			userID:  42,
			diaryID: 100,
			update: domain.DiaryUpdate{
				IsPrivate: mutationPtr(false),
			},
			wantCall: true,
		},
		{
			name:    "invalid_user",
			diaryID: 100,
			wantErr: domain.ErrInvalidOwner,
		},
		{
			name:    "invalid_diary_id",
			userID:  42,
			wantErr: domain.ErrInvalidDiaryID,
		},
		{
			name:    "empty_update",
			userID:  42,
			diaryID: 100,
			wantErr: domain.ErrEmptyDiaryUpdate,
		},
		{
			name:    "blank_name",
			userID:  42,
			diaryID: 100,
			update: domain.DiaryUpdate{
				Name: mutationPtr("   "),
			},
			wantErr: domain.ErrInvalidDiaryName,
		},
		{
			name:    "name_too_long",
			userID:  42,
			diaryID: 100,
			update: domain.DiaryUpdate{
				Name: mutationPtr(
					strings.Repeat("a", 101),
				),
			},
			wantErr: domain.ErrInvalidDiaryName,
		},
		{
			name:    "unicode_name_at_limit",
			userID:  42,
			diaryID: 100,
			update: domain.DiaryUpdate{
				Name: mutationPtr(
					strings.Repeat("é", 100),
				),
			},
			wantCall: true,
		},
		{
			name:    "description_too_long",
			userID:  42,
			diaryID: 100,
			update: domain.DiaryUpdate{
				DescriptionPresent: true,
				Description: mutationPtr(
					strings.Repeat("a", 1001),
				),
			},
			wantErr: domain.ErrInvalidDiaryDescription,
		},
		{
			name:    "not_found",
			userID:  42,
			diaryID: 100,
			update: domain.DiaryUpdate{
				Name: mutationPtr("New Diary"),
			},
			repoErr:  domain.ErrDiaryNotFound,
			wantErr:  domain.ErrDiaryNotFound,
			wantCall: true,
		},
		{
			name:    "database_failure",
			userID:  42,
			diaryID: 100,
			update: domain.DiaryUpdate{
				Name: mutationPtr("New Diary"),
			},
			repoErr:  databaseError,
			wantErr:  databaseError,
			wantCall: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false

			repo := &mockDiaryMutator{
				updateFunc: func(
					ctx context.Context,
					userID int64,
					diaryID int64,
					update domain.DiaryUpdate,
				) (*domain.Diary, error) {
					called = true

					if userID != tt.userID ||
						diaryID != tt.diaryID {
						t.Error("incorrect request IDs")
					}

					if tt.update.Name != nil {
						if update.Name == nil ||
							*update.Name != strings.TrimSpace(
								*tt.update.Name,
							) {
							t.Error("incorrect name")
						}
					}

					if update.DescriptionPresent !=
						tt.update.DescriptionPresent {
						t.Error("incorrect description presence")
					}

					if tt.update.Description == nil {
						if update.Description != nil {
							t.Error("unexpected description")
						}
					} else if update.Description == nil ||
						*update.Description !=
							*tt.update.Description {
						t.Error("incorrect description")
					}

					if tt.update.IsPrivate != nil {
						if update.IsPrivate == nil ||
							*update.IsPrivate !=
								*tt.update.IsPrivate {
							t.Error("incorrect privacy")
						}
					}

					if tt.repoErr != nil {
						return nil, tt.repoErr
					}

					return &domain.Diary{
						ID:      diaryID,
						OwnerID: userID,
					}, nil
				},
			}

			svc := NewDiaryMutationService(repo)

			result, err := svc.Update(
				t.Context(),
				tt.userID,
				tt.diaryID,
				tt.update,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected error %v, got %v",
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
				t.Fatal("missing updated diary")
			}

			if result.ID != tt.diaryID {
				t.Error("incorrect diary ID")
			}
		})
	}
}

func TestDeleteDiary(t *testing.T) {
	databaseError := errors.New("database failure")

	tests := []struct {
		name     string
		userID   int64
		diaryID  int64
		repoErr  error
		wantErr  error
		wantCall bool
	}{
		{
			name:     "successful_deletion",
			userID:   42,
			diaryID:  100,
			wantCall: true,
		},
		{
			name:    "invalid_user",
			diaryID: 100,
			wantErr: domain.ErrInvalidOwner,
		},
		{
			name:    "invalid_diary_id",
			userID:  42,
			wantErr: domain.ErrInvalidDiaryID,
		},
		{
			name:     "not_found",
			userID:   42,
			diaryID:  100,
			repoErr:  domain.ErrDiaryNotFound,
			wantErr:  domain.ErrDiaryNotFound,
			wantCall: true,
		},
		{
			name:     "database_failure",
			userID:   42,
			diaryID:  100,
			repoErr:  databaseError,
			wantErr:  databaseError,
			wantCall: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false

			repo := &mockDiaryMutator{
				deleteFunc: func(
					ctx context.Context,
					userID int64,
					diaryID int64,
				) error {
					called = true

					if userID != tt.userID ||
						diaryID != tt.diaryID {
						t.Error("incorrect request IDs")
					}

					return tt.repoErr
				},
			}

			svc := NewDiaryMutationService(repo)

			err := svc.Delete(
				t.Context(),
				tt.userID,
				tt.diaryID,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected error %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if called != tt.wantCall {
				t.Error("unexpected repository call")
			}
		})
	}
}
