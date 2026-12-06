package service

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/platform/security"
)

type emailVerificationRepositoryStub struct {
	user         *domain.User
	findErr      error
	issueErr     error
	verifyErr    error
	issueCalled  bool
	verifyCalled bool
	issuedCode   domain.EmailVerificationCode
	verifiedHash []byte
}

func (r *emailVerificationRepositoryStub) FindByID(
	_ context.Context,
	_ int64,
) (*domain.User, error) {

	return r.user, r.findErr
}

func (r *emailVerificationRepositoryStub) IssueEmailVerificationCode(
	_ context.Context,
	code domain.EmailVerificationCode,
) error {

	r.issueCalled = true
	r.issuedCode = code

	return r.issueErr
}

func (r *emailVerificationRepositoryStub) VerifyEmail(
	_ context.Context,
	_ int64,
	_ string,
	_ string,
	codeHash []byte,
) error {

	r.verifyCalled = true
	r.verifiedHash = codeHash

	return r.verifyErr
}

func newEmailVerificationTestService(
	t *testing.T,
) (
	*EmailVerificationService,
	*emailVerificationRepositoryStub,
	*passwordEmailSenderStub,
	*security.VerificationCodeManager,
) {

	t.Helper()

	repository := &emailVerificationRepositoryStub{
		user: &domain.User{
			ID:            1,
			Username:      "testuser",
			Email:         "user@example.com",
			PasswordHash:  "password-hash",
			EmailVerified: false,
		},
	}

	sender := &passwordEmailSenderStub{}

	manager, err := security.NewVerificationCodeManager(
		bytes.Repeat([]byte{42}, 32),
	)

	if err != nil {
		t.Fatal(err)
	}

	return NewEmailVerificationService(
		repository,
		manager,
		sender,
	), repository, sender, manager
}

func TestEmailVerificationRequest(t *testing.T) {

	t.Run("successful_request", func(t *testing.T) {

		svc, repo, sender, manager :=
			newEmailVerificationTestService(t)

		err := svc.RequestVerification(
			t.Context(),
			1,
		)

		if err != nil {
			t.Fatal(err)
		}

		if !repo.issueCalled {
			t.Fatal("verification code was not issued")
		}

		if len(sender.messages) != 1 {
			t.Fatal("expected one verification email")
		}

		message := sender.messages[0]

		if message.To != repo.user.Email {
			t.Fatal("incorrect email recipient")
		}

		const prefix = "Your verification code is: "

		_, remainder, found := strings.Cut(
			message.Body,
			prefix,
		)

		if !found {
			t.Fatal("verification code missing from email")
		}

		code, _, _ := strings.Cut(
			remainder,
			"\n",
		)

		if !manager.Verify(
			repo.user.ID,
			domain.PurposeEmailVerification,
			code,
			repo.issuedCode.CodeHash,
		) {

			t.Fatal("emailed code does not match stored hash")
		}
	})

	t.Run("already_verified", func(t *testing.T) {

		svc, repo, sender, _ :=
			newEmailVerificationTestService(t)

		repo.user.EmailVerified = true

		err := svc.RequestVerification(
			t.Context(),
			1,
		)

		if !errors.Is(
			err,
			domain.ErrEmailAlreadyVerified,
		) {

			t.Fatalf("unexpected error: %v", err)
		}

		if repo.issueCalled || len(sender.messages) != 0 {
			t.Fatal("unexpected verification email")
		}
	})

	t.Run("rate_limited", func(t *testing.T) {

		svc, repo, sender, _ :=
			newEmailVerificationTestService(t)

		repo.issueErr =
			domain.ErrEmailVerificationRateLimited

		err := svc.RequestVerification(
			t.Context(),
			1,
		)

		if !errors.Is(
			err,
			domain.ErrEmailVerificationRateLimited,
		) {

			t.Fatalf("unexpected error: %v", err)
		}

		if len(sender.messages) != 0 {
			t.Fatal("rate-limited request sent email")
		}
	})

	t.Run("locked_account", func(t *testing.T) {

		svc, repo, sender, _ :=
			newEmailVerificationTestService(t)

		repo.user.Locked = true

		err := svc.RequestVerification(
			t.Context(),
			1,
		)

		if !errors.Is(
			err,
			domain.ErrAccountLocked,
		) {

			t.Fatalf("unexpected error: %v", err)
		}

		if repo.issueCalled || len(sender.messages) != 0 {
			t.Fatal("locked account received email")
		}
	})
}

func TestEmailVerificationConfirm(t *testing.T) {

	t.Run("successful_verification", func(t *testing.T) {

		svc, repo, _, manager :=
			newEmailVerificationTestService(t)

		err := svc.VerifyEmail(
			t.Context(),
			1,
			"012345",
		)

		if err != nil {
			t.Fatal(err)
		}

		if !repo.verifyCalled {
			t.Fatal("repository verification not called")
		}

		expectedHash := manager.Hash(
			1,
			domain.PurposeEmailVerification,
			"012345",
		)

		if !bytes.Equal(
			repo.verifiedHash,
			expectedHash,
		) {

			t.Fatal("incorrect verification hash")
		}
	})

	t.Run("incorrect_code", func(t *testing.T) {

		svc, repo, _, _ :=
			newEmailVerificationTestService(t)

		repo.verifyErr =
			domain.ErrInvalidEmailVerificationCode

		err := svc.VerifyEmail(
			t.Context(),
			1,
			"654321",
		)

		if !errors.Is(
			err,
			domain.ErrInvalidEmailVerificationCode,
		) {

			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("malformed_code", func(t *testing.T) {

		svc, repo, _, _ :=
			newEmailVerificationTestService(t)

		err := svc.VerifyEmail(
			t.Context(),
			1,
			"ABC123",
		)

		if !errors.Is(
			err,
			domain.ErrInvalidEmailVerificationCode,
		) {

			t.Fatalf("unexpected error: %v", err)
		}

		if repo.verifyCalled {
			t.Fatal("malformed code reached repository")
		}
	})

	t.Run("already_verified", func(t *testing.T) {

		svc, repo, _, _ :=
			newEmailVerificationTestService(t)

		repo.user.EmailVerified = true

		err := svc.VerifyEmail(
			t.Context(),
			1,
			"012345",
		)

		if !errors.Is(
			err,
			domain.ErrEmailAlreadyVerified,
		) {

			t.Fatalf("unexpected error: %v", err)
		}

		if repo.verifyCalled {
			t.Fatal("unexpected repository verification")
		}
	})
}
