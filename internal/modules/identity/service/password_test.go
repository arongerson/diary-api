package service

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/platform/notification"
	"diary-api/internal/platform/security"
)

type passwordRepositoryStub struct {
	user         *domain.User
	findErr      error
	changeCalled bool
	issueCalled  bool
	resetCalled  bool
	issueErr     error
	resetErr     error
	issuedCode   domain.PasswordResetCode
}

func (r *passwordRepositoryStub) FindByID(
	_ context.Context,
	_ int64,
) (*domain.User, error) {

	return r.user, r.findErr
}

func (r *passwordRepositoryStub) FindByEmail(
	_ context.Context,
	_ string,
) (*domain.User, error) {

	return r.user, r.findErr
}

func (r *passwordRepositoryStub) ChangePassword(
	_ context.Context,
	_ int64,
	_ string,
	_ string,
) error {

	r.changeCalled = true
	return nil
}

func (r *passwordRepositoryStub) IssuePasswordResetCode(
	_ context.Context,
	code domain.PasswordResetCode,
) error {

	r.issueCalled = true
	r.issuedCode = code

	return r.issueErr
}

func (r *passwordRepositoryStub) ResetPassword(
	_ context.Context,
	_ int64,
	_ string,
	_ string,
	_ []byte,
	_ string,
) error {

	r.resetCalled = true

	return r.resetErr
}

type passwordOperationsStub struct {
	valid bool
}

func (h *passwordOperationsStub) Hash(
	_ string,
) (string, error) {

	return "new-password-hash", nil
}

func (h *passwordOperationsStub) Verify(
	_ string,
	_ string,
) (bool, error) {

	return h.valid, nil
}

type passwordEmailSenderStub struct {
	messages []notification.EmailMessage
}

func (s *passwordEmailSenderStub) Send(
	_ context.Context,
	message notification.EmailMessage,
) error {

	s.messages = append(
		s.messages,
		message,
	)

	return nil
}

func newPasswordTestService(
	t *testing.T,
) (
	*PasswordService,
	*passwordRepositoryStub,
	*passwordOperationsStub,
	*passwordEmailSenderStub,
) {

	t.Helper()

	repository := &passwordRepositoryStub{
		user: &domain.User{
			ID:            1,
			Username:      "testuser",
			Email:         "user@example.com",
			EmailVerified: true,
			PasswordHash:  "old-password-hash",
		},
	}

	hasher := &passwordOperationsStub{
		valid: true,
	}

	sender := &passwordEmailSenderStub{}

	manager, err := security.NewVerificationCodeManager(
		bytes.Repeat([]byte{42}, 32),
	)

	if err != nil {
		t.Fatal(err)
	}

	return NewPasswordService(
		repository,
		hasher,
		manager,
		sender,
	), repository, hasher, sender
}

func TestPasswordChange(t *testing.T) {

	tests := []struct {
		name        string
		current     string
		newPassword string
		valid       bool
		wantErr     error
		wantChange  bool
	}{
		{
			name:        "successful_change",
			current:     "OldPassword12345!",
			newPassword: "NewPassword12345!",
			valid:       true,
			wantChange:  true,
		},
		{
			name:        "incorrect_current_password",
			current:     "WrongPassword123!",
			newPassword: "NewPassword12345!",
			wantErr:     domain.ErrIncorrectCurrentPassword,
		},
		{
			name:        "password_unchanged",
			current:     "OldPassword12345!",
			newPassword: "OldPassword12345!",
			valid:       true,
			wantErr:     domain.ErrPasswordUnchanged,
		},
		{
			name:        "invalid_new_password",
			current:     "OldPassword12345!",
			newPassword: "short",
			valid:       true,
			wantErr:     domain.ErrInvalidNewPassword,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			svc, repo, hasher, _ :=
				newPasswordTestService(t)

			hasher.valid = tt.valid

			err := svc.ChangePassword(
				t.Context(),
				1,
				tt.current,
				tt.newPassword,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if repo.changeCalled != tt.wantChange {
				t.Fatal("unexpected password change")
			}
		})
	}
}

func TestPasswordForgot(t *testing.T) {

	t.Run("verified_account_receives_email", func(t *testing.T) {

		svc, repo, _, sender :=
			newPasswordTestService(t)

		err := svc.ForgotPassword(
			t.Context(),
			"user@example.com",
		)

		if err != nil {
			t.Fatal(err)
		}

		if !repo.issueCalled {
			t.Fatal("reset code was not issued")
		}

		if len(repo.issuedCode.CodeHash) != 32 {
			t.Fatal("invalid HMAC size")
		}

		if len(sender.messages) != 1 {
			t.Fatal("expected one reset email")
		}
	})

	t.Run("unknown_account", func(t *testing.T) {

		svc, repo, _, sender :=
			newPasswordTestService(t)

		repo.findErr = domain.ErrUserNotFound

		err := svc.ForgotPassword(
			t.Context(),
			"unknown@example.com",
		)

		if err != nil {
			t.Fatal(err)
		}

		if repo.issueCalled || len(sender.messages) != 0 {
			t.Fatal("unexpected reset code or email")
		}
	})

	t.Run("unverified_email", func(t *testing.T) {

		svc, repo, _, sender :=
			newPasswordTestService(t)

		repo.user.EmailVerified = false

		err := svc.ForgotPassword(
			t.Context(),
			"user@example.com",
		)

		if err != nil {
			t.Fatal(err)
		}

		if repo.issueCalled || len(sender.messages) != 0 {
			t.Fatal("unverified account received reset email")
		}
	})

	t.Run("rate_limited_request", func(t *testing.T) {

		svc, repo, _, sender :=
			newPasswordTestService(t)

		repo.issueErr = domain.ErrResetRateLimited

		err := svc.ForgotPassword(
			t.Context(),
			"user@example.com",
		)

		if err != nil {
			t.Fatal(err)
		}

		if len(sender.messages) != 0 {
			t.Fatal("rate-limited request sent email")
		}
	})
}

func TestPasswordReset(t *testing.T) {

	t.Run("successful_reset", func(t *testing.T) {

		svc, repo, _, _ :=
			newPasswordTestService(t)

		err := svc.ResetPassword(
			t.Context(),
			"user@example.com",
			"012345",
			"NewPassword12345!",
		)

		if err != nil {
			t.Fatal(err)
		}

		if !repo.resetCalled {
			t.Fatal("repository reset was not called")
		}
	})

	t.Run("invalid_code", func(t *testing.T) {

		svc, repo, _, _ :=
			newPasswordTestService(t)

		repo.resetErr = domain.ErrInvalidResetCode

		err := svc.ResetPassword(
			t.Context(),
			"user@example.com",
			"654321",
			"NewPassword12345!",
		)

		if !errors.Is(err, domain.ErrInvalidResetCode) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("malformed_code", func(t *testing.T) {

		svc, repo, _, _ :=
			newPasswordTestService(t)

		err := svc.ResetPassword(
			t.Context(),
			"user@example.com",
			"ABC123",
			"NewPassword12345!",
		)

		if !errors.Is(err, domain.ErrInvalidResetCode) {
			t.Fatalf("unexpected error: %v", err)
		}

		if repo.resetCalled {
			t.Fatal("malformed code reached repository")
		}
	})
}
