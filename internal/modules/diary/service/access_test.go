package service

import (
	"context"
	"errors"
	"testing"

	"diary-api/internal/modules/diary/domain"
)

type mockAccessGranter struct {
	grantFunc func(
		context.Context,
		int64,
		int64,
		int64,
		domain.AccessPermission,
	) (*domain.DiaryAccess, error)
}

func (m *mockAccessGranter) Grant(
	ctx context.Context,
	actorID int64,
	diaryID int64,
	targetUserID int64,
	permission domain.AccessPermission,
) (*domain.DiaryAccess, error) {
	return m.grantFunc(
		ctx,
		actorID,
		diaryID,
		targetUserID,
		permission,
	)
}

func TestGrantAccess(t *testing.T) {
	databaseError := errors.New("database failure")

	validInput := GrantAccessInput{
		ActorID:      5,
		DiaryID:      42,
		TargetUserID: 17,
		Permission:   domain.PermissionReadWrite,
	}

	tests := []struct {
		name     string
		modify   func(*GrantAccessInput)
		repoErr  error
		wantErr  error
		wantCall bool
	}{
		{
			name:     "read_write_permission",
			wantCall: true,
		},
		{
			name: "read_permission",
			modify: func(input *GrantAccessInput) {
				input.Permission = domain.PermissionRead
			},
			wantCall: true,
		},
		{
			name: "invalid_actor",
			modify: func(input *GrantAccessInput) {
				input.ActorID = 0
			},
			wantErr: domain.ErrInvalidOwner,
		},
		{
			name: "invalid_diary",
			modify: func(input *GrantAccessInput) {
				input.DiaryID = 0
			},
			wantErr: domain.ErrInvalidDiaryID,
		},
		{
			name: "invalid_target_user",
			modify: func(input *GrantAccessInput) {
				input.TargetUserID = 0
			},
			wantErr: domain.ErrInvalidAccessGrant,
		},
		{
			name: "negative_target_user",
			modify: func(input *GrantAccessInput) {
				input.TargetUserID = -1
			},
			wantErr: domain.ErrInvalidAccessGrant,
		},
		{
			name: "empty_permission",
			modify: func(input *GrantAccessInput) {
				input.Permission = ""
			},
			wantErr: domain.ErrInvalidAccessGrant,
		},
		{
			name: "unknown_permission",
			modify: func(input *GrantAccessInput) {
				input.Permission = "ADMIN"
			},
			wantErr: domain.ErrInvalidAccessGrant,
		},
		{
			name: "lowercase_permission",
			modify: func(input *GrantAccessInput) {
				input.Permission = "read"
			},
			wantErr: domain.ErrInvalidAccessGrant,
		},
		{
			name: "permission_with_whitespace",
			modify: func(input *GrantAccessInput) {
				input.Permission = "READ "
			},
			wantErr: domain.ErrInvalidAccessGrant,
		},
		{
			name: "self_grant",
			modify: func(input *GrantAccessInput) {
				input.TargetUserID = input.ActorID
			},
			wantErr: domain.ErrSelfAccessGrant,
		},
		{
			name:     "diary_not_found",
			repoErr:  domain.ErrDiaryNotFound,
			wantErr:  domain.ErrDiaryNotFound,
			wantCall: true,
		},
		{
			name:     "private_diary",
			repoErr:  domain.ErrDiaryIsPrivate,
			wantErr:  domain.ErrDiaryIsPrivate,
			wantCall: true,
		},
		{
			name:     "forbidden",
			repoErr:  domain.ErrAccessManagementForbidden,
			wantErr:  domain.ErrAccessManagementForbidden,
			wantCall: true,
		},
		{
			name:     "target_not_found",
			repoErr:  domain.ErrTargetUserNotFound,
			wantErr:  domain.ErrTargetUserNotFound,
			wantCall: true,
		},
		{
			name:     "duplicate_grant",
			repoErr:  domain.ErrDiaryAccessExists,
			wantErr:  domain.ErrDiaryAccessExists,
			wantCall: true,
		},
		{
			name:     "database_failure",
			repoErr:  databaseError,
			wantErr:  databaseError,
			wantCall: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := validInput

			if tt.modify != nil {
				tt.modify(&input)
			}

			called := false

			repo := &mockAccessGranter{
				grantFunc: func(
					ctx context.Context,
					actorID int64,
					diaryID int64,
					targetUserID int64,
					permission domain.AccessPermission,
				) (*domain.DiaryAccess, error) {
					called = true

					if actorID != input.ActorID ||
						diaryID != input.DiaryID ||
						targetUserID != input.TargetUserID ||
						permission != input.Permission {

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

			svc := NewAccessService(repo)

			result, err := svc.Grant(
				t.Context(),
				input,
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
				t.Fatal("expected access result")
			}

			if result.DiaryID != input.DiaryID ||
				result.UserID != input.TargetUserID ||
				result.GrantedBy != input.ActorID ||
				result.Permission != input.Permission {

				t.Error("incorrect access result")
			}
		})
	}
}
