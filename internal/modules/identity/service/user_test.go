package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"diary-api/internal/modules/identity/domain"
)

type mockUserReader struct {
	findFunc func(
		context.Context,
		int64,
	) (*domain.User, error)
}

func (m *mockUserReader) FindByID(
	ctx context.Context,
	userID int64,
) (*domain.User, error) {
	return m.findFunc(ctx, userID)
}

func TestGetProfile(t *testing.T) {
	future := time.Now().UTC().Add(time.Hour)
	past := time.Now().UTC().Add(-time.Hour)

	databaseError := errors.New("database unavailable")

	tests := []struct {
		name     string
		userID   int64
		user     *domain.User
		repoErr  error
		wantErr  error
		wantCall bool
	}{
		{
			name:   "successful_profile",
			userID: 42,
			user: &domain.User{
				ID:       42,
				Username: "testuser",
			},
			wantCall: true,
		},
		{
			name:    "invalid_user_ID",
			userID:  0,
			wantErr: domain.ErrInvalidCredentials,
		},
		{
			name:     "user_not_found",
			userID:   42,
			repoErr:  domain.ErrUserNotFound,
			wantErr:  domain.ErrUserNotFound,
			wantCall: true,
		},
		{
			name:   "permanently_locked",
			userID: 42,
			user: &domain.User{
				ID:     42,
				Locked: true,
			},
			wantErr:  domain.ErrAccountLocked,
			wantCall: true,
		},
		{
			name:   "temporarily_locked",
			userID: 42,
			user: &domain.User{
				ID:          42,
				LockedUntil: &future,
			},
			wantErr:  domain.ErrAccountLocked,
			wantCall: true,
		},
		{
			name:   "expired_lockout",
			userID: 42,
			user: &domain.User{
				ID:          42,
				LockedUntil: &past,
			},
			wantCall: true,
		},
		{
			name:     "database_failure",
			userID:   42,
			repoErr:  databaseError,
			wantErr:  databaseError,
			wantCall: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false

			repo := &mockUserReader{
				findFunc: func(
					ctx context.Context,
					userID int64,
				) (*domain.User, error) {
					called = true

					if userID != tt.userID {
						t.Error("incorrect user ID")
					}

					return tt.user, tt.repoErr
				},
			}

			svc := NewUserService(repo)

			user, err := svc.GetProfile(
				t.Context(),
				tt.userID,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected error %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if called != tt.wantCall {
				t.Error("unexpected repository invocation")
			}

			if tt.wantErr != nil {
				if user != nil {
					t.Fatal("expected nil user")
				}

				return
			}

			if user == nil || user.ID != tt.userID {
				t.Fatal("incorrect user profile")
			}
		})
	}
}
