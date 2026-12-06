package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/platform/notification"
	"diary-api/internal/platform/security"
)

type EmailVerificationRepository interface {
	FindByID(
		ctx context.Context,
		userID int64,
	) (*domain.User, error)

	IssueEmailVerificationCode(
		ctx context.Context,
		code domain.EmailVerificationCode,
	) error

	VerifyEmail(
		ctx context.Context,
		userID int64,
		expectedEmail string,
		expectedPasswordHash string,
		submittedCodeHash []byte,
	) error
}

type EmailVerificationService struct {
	repository EmailVerificationRepository
	codes      *security.VerificationCodeManager
	email      notification.EmailSender
}

func NewEmailVerificationService(
	repository EmailVerificationRepository,
	codes *security.VerificationCodeManager,
	email notification.EmailSender,
) *EmailVerificationService {

	return &EmailVerificationService{
		repository: repository,
		codes:      codes,
		email:      email,
	}
}

func (s *EmailVerificationService) getAccount(
	ctx context.Context,
	userID int64,
) (*domain.User, error) {

	if userID <= 0 {
		return nil, domain.ErrInvalidCredentials
	}

	user, err := s.repository.FindByID(
		ctx,
		userID,
	)

	if err != nil {
		return nil, err
	}

	if user.Locked ||
		(user.LockedUntil != nil &&
			time.Now().UTC().Before(*user.LockedUntil)) {

		return nil, domain.ErrAccountLocked
	}

	if user.EmailVerified {
		return nil, domain.ErrEmailAlreadyVerified
	}

	return user, nil
}

func (s *EmailVerificationService) RequestVerification(
	ctx context.Context,
	userID int64,
) error {

	user, err := s.getAccount(
		ctx,
		userID,
	)

	if err != nil {
		return err
	}

	code, err := s.codes.Generate()

	if err != nil {
		return err
	}

	err = s.repository.IssueEmailVerificationCode(
		ctx,
		domain.EmailVerificationCode{
			UserID:               user.ID,
			ExpectedEmail:        user.Email,
			ExpectedPasswordHash: user.PasswordHash,
			CodeHash: s.codes.Hash(
				user.ID,
				domain.PurposeEmailVerification,
				code,
			),
			ExpiresAt: time.Now().UTC().Add(
				domain.EmailVerificationTTL,
			),
		},
	)

	if err != nil {
		return err
	}

	err = s.email.Send(
		ctx,
		notification.EmailMessage{
			To:      user.Email,
			Subject: "Diary - Verify Your Email",
			Body: fmt.Sprintf(
				"Please verify your email address.\n\n"+
					"Your verification code is: %s\n\n"+
					"This code expires in 10 minutes.\n\n"+
					"If you did not request this, "+
					"you can ignore this email.",
				code,
			),
		},
	)

	if err != nil {

		slog.Error(
			"email verification delivery failed",
			"userID", user.ID,
		)

		return fmt.Errorf(
			"send email verification message: %w",
			err,
		)
	}

	return nil
}

func (s *EmailVerificationService) VerifyEmail(
	ctx context.Context,
	userID int64,
	code string,
) error {

	if !validResetCode(code) {
		return domain.ErrInvalidEmailVerificationCode
	}

	user, err := s.getAccount(
		ctx,
		userID,
	)

	if err != nil {
		return err
	}

	return s.repository.VerifyEmail(
		ctx,
		user.ID,
		user.Email,
		user.PasswordHash,
		s.codes.Hash(
			user.ID,
			domain.PurposeEmailVerification,
			code,
		),
	)
}
