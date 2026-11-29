package service

import (
	"context"
	"errors"
	"testing"

	"diary-api/internal/modules/identity/domain"
)

type mockUserRepository struct {
	user *domain.User
	err  error
}

func (m *mockUserRepository) Create(
	ctx context.Context,
	user *domain.User,
) error {
	if m.err != nil {
		return m.err
	}

	user.ID = 1
	m.user = user

	return nil
}

type mockPasswordHasher struct {
	hash string
	err  error
}

func (m mockPasswordHasher) Hash(
	password string,
) (string, error) {
	return m.hash, m.err
}

func TestRegister(t *testing.T) {
	input := RegisterInput{
		Username: "testuser",
		Password: "MySecurePassword123!",
		Email:    "TESTUSER@example.com",
	}

	t.Run("successful registration", func(t *testing.T) {
		repo := &mockUserRepository{}

		hasher := mockPasswordHasher{
			hash: "mock-password-hash",
		}

		svc := NewAuthService(repo, hasher)

		user, err := svc.Register(
			context.Background(),
			input,
		)

		if err != nil {
			t.Fatalf("register: %v", err)
		}

		if user.ID != 1 {
			t.Errorf("expected ID 1, got %d", user.ID)
		}

		if user.Email != "testuser@example.com" {
			t.Errorf("email was not normalized")
		}

		if repo.user == nil {
			t.Fatal("user was not persisted")
		}

		if repo.user.PasswordHash != hasher.hash {
			t.Error("hashed password was not persisted")
		}
	})

	t.Run("duplicate account", func(t *testing.T) {
		repo := &mockUserRepository{
			err: domain.ErrUserAlreadyExists,
		}

		svc := NewAuthService(
			repo,
			mockPasswordHasher{hash: "mock-hash"},
		)

		user, err := svc.Register(
			context.Background(),
			input,
		)

		if user != nil {
			t.Error("expected nil user")
		}

		if !errors.Is(err, domain.ErrUserAlreadyExists) {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("password hashing failure", func(t *testing.T) {
		repo := &mockUserRepository{}

		hashError := errors.New("hashing failed")

		svc := NewAuthService(
			repo,
			mockPasswordHasher{err: hashError},
		)

		user, err := svc.Register(
			context.Background(),
			input,
		)

		if user != nil {
			t.Error("expected nil user")
		}

		if !errors.Is(err, hashError) {
			t.Errorf("unexpected error: %v", err)
		}

		if repo.user != nil {
			t.Error("repository should not persist user")
		}
	})

	t.Run("database failure", func(t *testing.T) {
		dbError := errors.New("database unavailable")

		repo := &mockUserRepository{
			err: dbError,
		}

		svc := NewAuthService(
			repo,
			mockPasswordHasher{hash: "mock-hash"},
		)

		user, err := svc.Register(
			context.Background(),
			input,
		)

		if user != nil {
			t.Error("expected nil user")
		}

		if !errors.Is(err, dbError) {
			t.Errorf("unexpected error: %v", err)
		}
	})
}
