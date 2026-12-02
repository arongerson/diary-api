package service

import (
	"context"
	"errors"
	"testing"

	"diary-api/internal/modules/diary/domain"
)

type mockAccessRevoker struct {
	revokeFunc func(
		context.Context,
		int64,
		int64,
		int64,
	) error
}

func (m *mockAccessRevoker) Revoke(
	ctx context.Context,
	actorID int64,
	diaryID int64,
	targetUserID int64,
) error {

	return m.revokeFunc(
		ctx,
		actorID,
		diaryID,
		targetUserID,
	)
}

func TestRevokeAccess(t *testing.T) {

	databaseError := errors.New("database failure")

	tests := []struct {
		name         string
		actorID      int64
		diaryID      int64
		targetUserID int64
		repoErr      error
		wantErr      error
		wantCall     bool
	}{
		{
			name:         "successful_revocation",
			actorID:      5,
			diaryID:      42,
			targetUserID: 17,
			wantCall:     true,
		},
		{
			name:         "invalid_actor",
			diaryID:      42,
			targetUserID: 17,
			wantErr:      domain.ErrInvalidOwner,
		},
		{
			name:         "negative_actor",
			actorID:      -1,
			diaryID:      42,
			targetUserID: 17,
			wantErr:      domain.ErrInvalidOwner,
		},
		{
			name:         "invalid_diary",
			actorID:      5,
			targetUserID: 17,
			wantErr:      domain.ErrInvalidDiaryID,
		},
		{
			name:         "negative_diary",
			actorID:      5,
			diaryID:      -1,
			targetUserID: 17,
			wantErr:      domain.ErrInvalidDiaryID,
		},
		{
			name:    "invalid_target",
			actorID: 5,
			diaryID: 42,
			wantErr: domain.ErrInvalidAccessTarget,
		},
		{
			name:         "negative_target",
			actorID:      5,
			diaryID:      42,
			targetUserID: -1,
			wantErr:      domain.ErrInvalidAccessTarget,
		},
		{
			name:         "diary_not_found",
			actorID:      5,
			diaryID:      42,
			targetUserID: 17,
			repoErr:      domain.ErrDiaryNotFound,
			wantErr:      domain.ErrDiaryNotFound,
			wantCall:     true,
		},
		{
			name:         "forbidden",
			actorID:      5,
			diaryID:      42,
			targetUserID: 17,
			repoErr:      domain.ErrAccessManagementForbidden,
			wantErr:      domain.ErrAccessManagementForbidden,
			wantCall:     true,
		},
		{
			name:         "grant_not_found",
			actorID:      5,
			diaryID:      42,
			targetUserID: 17,
			repoErr:      domain.ErrAccessGrantNotFound,
			wantErr:      domain.ErrAccessGrantNotFound,
			wantCall:     true,
		},
		{
			name:         "cannot_revoke_owner",
			actorID:      5,
			diaryID:      42,
			targetUserID: 5,
			repoErr:      domain.ErrCannotRevokeOwnerAccess,
			wantErr:      domain.ErrCannotRevokeOwnerAccess,
			wantCall:     true,
		},
		{
			name:         "database_failure",
			actorID:      5,
			diaryID:      42,
			targetUserID: 17,
			repoErr:      databaseError,
			wantErr:      databaseError,
			wantCall:     true,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			called := false

			repo := &mockAccessRevoker{
				revokeFunc: func(
					ctx context.Context,
					actorID int64,
					diaryID int64,
					targetUserID int64,
				) error {

					called = true

					if actorID != tt.actorID ||
						diaryID != tt.diaryID ||
						targetUserID != tt.targetUserID {

						t.Error(
							"incorrect repository arguments",
						)
					}

					return tt.repoErr
				},
			}

			svc := NewAccessRevokeService(repo)

			err := svc.Revoke(
				t.Context(),
				tt.actorID,
				tt.diaryID,
				tt.targetUserID,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected error %v, got %v",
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
