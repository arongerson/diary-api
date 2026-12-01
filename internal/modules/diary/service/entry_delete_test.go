package service

import (
	"context"
	"errors"
	"math"
	"testing"

	"diary-api/internal/modules/diary/domain"
)

type mockEntryDeleter struct {
	deleteFunc func(
		context.Context,
		int64,
		int64,
		int64,
		int64,
	) error
}

func (m *mockEntryDeleter) Delete(
	ctx context.Context,
	userID int64,
	diaryID int64,
	entryID int64,
	expectedVersion int64,
) error {
	return m.deleteFunc(
		ctx,
		userID,
		diaryID,
		entryID,
		expectedVersion,
	)
}

func TestDeleteEntry(t *testing.T) {
	databaseError := errors.New("database failure")

	tests := []struct {
		name     string
		userID   int64
		diaryID  int64
		entryID  int64
		version  int64
		repoErr  error
		wantErr  error
		wantCall bool
	}{
		{
			"success",
			7, 42, 15, 2,
			nil, nil, true,
		},
		{
			"invalid_user",
			0, 42, 15, 2,
			nil, domain.ErrInvalidOwner, false,
		},
		{
			"invalid_diary",
			7, 0, 15, 2,
			nil, domain.ErrInvalidDiaryID, false,
		},
		{
			"invalid_entry",
			7, 42, 0, 2,
			nil, domain.ErrInvalidEntryID, false,
		},
		{
			"zero_version",
			7, 42, 15, 0,
			nil, domain.ErrInvalidEntryDelete, false,
		},
		{
			"negative_version",
			7, 42, 15, -1,
			nil, domain.ErrInvalidEntryDelete, false,
		},
		{
			"version_overflow",
			7, 42, 15, math.MaxInt64,
			nil, domain.ErrInvalidEntryDelete, false,
		},
		{
			"entry_not_found",
			7, 42, 15, 2,
			domain.ErrEntryNotFound,
			domain.ErrEntryNotFound,
			true,
		},
		{
			"deletion_forbidden",
			7, 42, 15, 2,
			domain.ErrEntryDeleteForbidden,
			domain.ErrEntryDeleteForbidden,
			true,
		},
		{
			"version_conflict",
			7, 42, 15, 2,
			domain.ErrEntryVersionConflict,
			domain.ErrEntryVersionConflict,
			true,
		},
		{
			"database_failure",
			7, 42, 15, 2,
			databaseError,
			databaseError,
			true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false

			repo := &mockEntryDeleter{
				deleteFunc: func(
					ctx context.Context,
					userID int64,
					diaryID int64,
					entryID int64,
					version int64,
				) error {
					called = true

					if userID != tt.userID ||
						diaryID != tt.diaryID ||
						entryID != tt.entryID ||
						version != tt.version {

						t.Error(
							"incorrect repository arguments",
						)
					}

					return tt.repoErr
				},
			}

			svc := NewEntryDeleteService(repo)

			err := svc.Delete(
				t.Context(),
				tt.userID,
				tt.diaryID,
				tt.entryID,
				tt.version,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if called != tt.wantCall {
				t.Errorf(
					"expected repository call %v, got %v",
					tt.wantCall,
					called,
				)
			}
		})
	}
}
