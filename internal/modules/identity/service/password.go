package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-playground/validator/v10"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/platform/notification"
	"diary-api/internal/platform/security"
)

type PasswordRepository interface {
	FindByID(
		ctx context.Context,
		userID int64,
	) (*domain.User, error)

	FindByEmail(
		ctx context.Context,
		email string,
	) (*domain.User, error)

	ChangePassword(
		ctx context.Context,
		userID int64,
		expectedPasswordHash string,
		newPasswordHash string,
	) error

	IssuePasswordResetCode(
		ctx context.Context,
		code domain.PasswordResetCode,
	) error

	ResetPassword(
		ctx context.Context,
		userID int64,
		expectedEmail string,
		expectedPasswordHash string,
		submittedCodeHash []byte,
		newPasswordHash string,
	) error
}

type PasswordOperations interface {
	Hash(password string) (string, error)

	Verify(
		password string,
		encodedHash string,
	) (bool, error)
}

type PasswordService struct {
	repository PasswordRepository
	hasher     PasswordOperations
	codes      *security.VerificationCodeManager
	email      notification.EmailSender
	validate   *validator.Validate
}

func NewPasswordService(
	repository PasswordRepository,
	hasher PasswordOperations,
	codes *security.VerificationCodeManager,
	email notification.EmailSender,
) *PasswordService {

	return &PasswordService{
		repository: repository,
		hasher:     hasher,
		codes:      codes,
		email:      email,
		validate:   validator.New(),
	}
}

func validNewPassword(password string) bool {

	if !utf8.ValidString(password) {
		return false
	}

	length := utf8.RuneCountInString(password)

	return length >= 15 && length <= 128
}

func validResetCode(code string) bool {

	if len(code) != 6 {
		return false
	}

	for _, character := range code {

		if character < '0' || character > '9' {
			return false
		}
	}

	return true
}

func (s *PasswordService) ChangePassword(
	ctx context.Context,
	userID int64,
	currentPassword string,
	newPassword string,
) error {

	if userID <= 0 {
		return domain.ErrInvalidCredentials
	}

	if !validNewPassword(newPassword) {
		return domain.ErrInvalidNewPassword
	}

	if currentPassword == "" {
		return domain.ErrCurrentPasswordRequired
	}

	if utf8.RuneCountInString(currentPassword) > 128 {
		return domain.ErrIncorrectCurrentPassword
	}

	user, err := s.repository.FindByID(
		ctx,
		userID,
	)

	if err != nil {
		return err
	}

	if user.Locked ||
		(user.LockedUntil != nil &&
			time.Now().UTC().Before(*user.LockedUntil)) {

		return domain.ErrAccountLocked
	}

	valid, err := verifyPassword(ctx, s.hasher,
		currentPassword,
		user.PasswordHash,
	)

	if err != nil {
		return err
	}

	if !valid {
		return domain.ErrIncorrectCurrentPassword
	}

	if currentPassword == newPassword {
		return domain.ErrPasswordUnchanged
	}

	newHash, err := hashPassword(ctx, s.hasher, newPassword)

	if err != nil {
		return err
	}

	err = s.repository.ChangePassword(
		ctx,
		userID,
		user.PasswordHash,
		newHash,
	)
	if err == nil {
		securityNotice(ctx, s.email, user, "Password changed")
	}
	return err
}

func (s *PasswordService) ForgotPassword(
	ctx context.Context,
	email string,
) error {

	email = strings.ToLower(
		strings.TrimSpace(email),
	)

	if err := s.validate.Var(
		email,
		"required,email,max=254",
	); err != nil {

		return domain.ErrInvalidProfileUpdate
	}

	user, err := s.repository.FindByEmail(
		ctx,
		email,
	)

	if errors.Is(err, domain.ErrUserNotFound) {
		return nil
	}

	if err != nil {
		return err
	}

	if user.Locked || !user.EmailVerified {
		return nil
	}

	code, err := s.codes.Generate()

	if err != nil {
		return err
	}

	err = s.repository.IssuePasswordResetCode(
		ctx,
		domain.PasswordResetCode{
			UserID:               user.ID,
			ExpectedEmail:        user.Email,
			ExpectedPasswordHash: user.PasswordHash,
			CodeHash: s.codes.Hash(
				user.ID,
				domain.PurposePasswordReset,
				code,
			),
			ExpiresAt: time.Now().UTC().Add(
				domain.ResetCodeTTL,
			),
		},
	)

	switch {

	case errors.Is(err, domain.ErrResetRateLimited),
		errors.Is(err, domain.ErrResetNotEligible),
		errors.Is(err, domain.ErrAccountChanged):

		return nil

	case err != nil:
		return err
	}

	err = s.email.Send(
		ctx,
		notification.EmailMessage{
			To:      user.Email,
			Subject: "Diary - Password Reset",
			Body: fmt.Sprintf(
				"You requested a password reset.\n\n"+
					"Your verification code is: %s\n\n"+
					"This code expires in 10 minutes.\n\n"+
					"If you did not request this, "+
					"you can ignore this email.",
				code,
			),
		},
	)

	if err != nil {

		// Do not expose delivery failures to the caller.
		slog.Error(
			"password reset email delivery failed",
			"userID", user.ID,
		)
	}

	return nil
}

func (s *PasswordService) ResetPassword(
	ctx context.Context,
	email string,
	code string,
	newPassword string,
) error {

	email = strings.ToLower(
		strings.TrimSpace(email),
	)

	if !validNewPassword(newPassword) {
		return domain.ErrInvalidNewPassword
	}

	if !validResetCode(code) {
		return domain.ErrInvalidResetCode
	}

	if err := s.validate.Var(
		email,
		"required,email,max=254",
	); err != nil {

		return domain.ErrInvalidResetCode
	}

	user, err := s.repository.FindByEmail(
		ctx,
		email,
	)

	if errors.Is(err, domain.ErrUserNotFound) {
		return domain.ErrInvalidResetCode
	}

	if err != nil {
		return err
	}

	if user.Locked || !user.EmailVerified {
		return domain.ErrInvalidResetCode
	}

	newHash, err := hashPassword(ctx, s.hasher, newPassword)

	if err != nil {
		return err
	}

	err = s.repository.ResetPassword(
		ctx,
		user.ID,
		user.Email,
		user.PasswordHash,
		s.codes.Hash(
			user.ID,
			domain.PurposePasswordReset,
			code,
		),
		newHash,
	)

	if errors.Is(err, domain.ErrResetNotEligible) ||
		errors.Is(err, domain.ErrAccountChanged) {

		return domain.ErrInvalidResetCode
	}

	if err == nil {
		securityNotice(ctx, s.email, user, "Password reset")
	}
	return err
}
