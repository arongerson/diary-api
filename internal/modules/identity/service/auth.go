package service

import (
	"context"
	"fmt"
	"strings"

	"diary-api/internal/modules/identity/domain"
)

type UserRepository interface {
	Create(ctx context.Context, user *domain.User) error
}

type PasswordHasher interface {
	Hash(password string) (string, error)
}

type RegisterInput struct {
	Username    string
	Password    string
	Email       string
	PhoneNumber *string
}

type AuthService struct {
	users  UserRepository
	hasher PasswordHasher
}

func NewAuthService(
	users UserRepository,
	hasher PasswordHasher,
) *AuthService {
	return &AuthService{
		users:  users,
		hasher: hasher,
	}
}

func (s *AuthService) Register(
	ctx context.Context,
	input RegisterInput,
) (*domain.User, error) {
	passwordHash, err := hashPassword(ctx, s.hasher, input.Password)

	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	user := &domain.User{
		Username:     strings.TrimSpace(input.Username),
		PasswordHash: passwordHash,
		Email: strings.ToLower(
			strings.TrimSpace(input.Email),
		),
		PhoneNumber: input.PhoneNumber,
	}

	if err := s.users.Create(ctx, user); err != nil {
		return nil, fmt.Errorf("register user: %w", err)
	}

	return user, nil
}
