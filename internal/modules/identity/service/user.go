package service

import (
	"context"
	"fmt"
	"time"

	"diary-api/internal/modules/identity/domain"
)

type UserReader interface {
	FindByID(
		ctx context.Context,
		userID int64,
	) (*domain.User, error)
}

type UserService struct {
	users UserReader
}

func NewUserService(
	users UserReader,
) *UserService {
	return &UserService{
		users: users,
	}
}

func (s *UserService) GetProfile(
	ctx context.Context,
	userID int64,
) (*domain.User, error) {
	if userID <= 0 {
		return nil, domain.ErrInvalidCredentials
	}

	user, err := s.users.FindByID(
		ctx,
		userID,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"retrieve user profile: %w",
			err,
		)
	}

	if user.Locked {
		return nil, domain.ErrAccountLocked
	}

	if user.LockedUntil != nil &&
		time.Now().UTC().Before(*user.LockedUntil) {

		return nil, domain.ErrAccountLocked
	}

	return user, nil
}
