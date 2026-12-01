package service

import (
	"context"
	"errors"
	"testing"

	"diary-api/internal/modules/diary/domain"
)

type mockAccessPermissionUpdater struct {
	updateFunc func(
		context.Context,
		int64,
		int64,
		int64,
		domain.AccessPermission,
	) (*domain.DiaryAccess, error)
}

func (m *mockAccessPermissionUpdater) UpdatePermission(
	ctx context.Context,
	actorID int64,
	diaryID int64,
	targetUserID int64,
	permission domain.AccessPermission,
) (*domain.DiaryAccess, error) {

	return m.updateFunc(
		ctx,
		actorID,
		diaryID,
		targetUserID,
		permission,
	)
}

func TestUpdateAccessPermission(t *testing.T) {

	databaseError := errors.New("database failure")

	tests := []struct {
		name         string
		actorID      int64
		diaryID      int64
		targetUserID int64
		permission   domain.AccessPermission
		repoErr      error
		wantErr      error
		wantCall     bool
	}{
		{
			name:         "upgrade_permission",
			actorID:      5,
			diaryID:      42,
			targetUserID: 17,
			permission:   "READ_WRITE",
			wantCall:     true,
		},
		{
			name:         "downgrade_permission",
			actorID:      5,
			diaryID:      42,
			targetUserID: 17,
			permission:   "READ",
			wantCall:     true,
		},
		{
			name:         "invalid_actor",
			diaryID:      42,
			targetUserID: 17,
			permission:   "READ",
			wantErr:      domain.ErrInvalidOwner,
		},
		{
			name:         "invalid_diary",
			actorID:      5,
			targetUserID: 17,
			permission:   "READ",
			wantErr:      domain.ErrInvalidDiaryID,
		},
		{
			name:       "zero_target",
			actorID:    5,
			diaryID:    42,
			permission: "READ",
			wantErr:    domain.ErrInvalidAccessTarget,
		},
		{
			name:         "negative_target",
			actorID:      5,
			diaryID:      42,
			targetUserID: -1,
			permission:   "READ",
			wantErr:      domain.ErrInvalidAccessTarget,
		},
		{
			name:         "invalid_permission",
			actorID:      5,
			diaryID:      42,
			targetUserID: 17,
			permission:   "ADMIN",
			wantErr:      domain.ErrInvalidPermissionUpdate,
		},
		{
			name:         "empty_permission",
			actorID:      5,
			diaryID:      42,
			targetUserID: 17,
			wantErr:      domain.ErrInvalidPermissionUpdate,
		},
		{
			name:         "lowercase_permission",
			actorID:      5,
			diaryID:      42,
			targetUserID: 17,
			permission:   "read",
			wantErr:      domain.ErrInvalidPermissionUpdate,
		},
		{
			name:         "diary_not_found",
			actorID:      5,
			diaryID:      42,
			targetUserID: 17,
			permission:   "READ",
			repoErr:      domain.ErrDiaryNotFound,
			wantErr:      domain.ErrDiaryNotFound,
			wantCall:     true,
		},
		{
			name:         "forbidden",
			actorID:      5,
			diaryID:      42,
			targetUserID: 17,
			permission:   "READ",
			repoErr:      domain.ErrAccessManagementForbidden,
			wantErr:      domain.ErrAccessManagementForbidden,
			wantCall:     true,
		},
		{
			name:         "grant_not_found",
			actorID:      5,
			diaryID:      42,
			targetUserID: 17,
			permission:   "READ",
			repoErr:      domain.ErrAccessGrantNotFound,
			wantErr:      domain.ErrAccessGrantNotFound,
			wantCall:     true,
		},
		{
			name:         "cannot_modify_owner",
			actorID:      5,
			diaryID:      42,
			targetUserID: 5,
			permission:   "READ",
			repoErr:      domain.ErrCannotModifyOwnerAccess,
			wantErr:      domain.ErrCannotModifyOwnerAccess,
			wantCall:     true,
		},
		{
			name:         "database_failure",
			actorID:      5,
			diaryID:      42,
			targetUserID: 17,
			permission:   "READ",
			repoErr:      databaseError,
			wantErr:      databaseError,
			wantCall:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			called := false

			repo := &mockAccessPermissionUpdater{
				updateFunc: func(
					ctx context.Context,
					actorID int64,
					diaryID int64,
					targetUserID int64,
					permission domain.AccessPermission,
				) (*domain.DiaryAccess, error) {

					called = true

					if actorID != tt.actorID ||
						diaryID != tt.diaryID ||
						targetUserID != tt.targetUserID ||
						permission != tt.permission {

						t.Error(
							"incorrect repository arguments",
						)
					}

					if tt.repoErr != nil {
						return nil, tt.repoErr
					}

					return &domain.DiaryAccess{
						DiaryID:    diaryID,
						UserID:     targetUserID,
						Permission: permission,
						GrantedBy:  actorID,
					}, nil
				},
			}

			svc := NewAccessUpdateService(repo)

			result, err := svc.UpdatePermission(
				t.Context(),
				tt.actorID,
				tt.diaryID,
				tt.targetUserID,
				tt.permission,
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
				t.Fatal("expected access grant")
			}

			if result.DiaryID != tt.diaryID ||
				result.UserID != tt.targetUserID ||
				result.Permission != tt.permission ||
				result.GrantedBy != tt.actorID {

				t.Error("incorrect access grant")
			}
		})
	}
}
