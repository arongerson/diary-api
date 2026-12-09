package service

import (
	"context"
	"diary-api/internal/platform/notification"
	"fmt"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"

	"diary-api/internal/modules/identity/domain"
)

type AccountRepository interface {
	FindByID(
		ctx context.Context,
		userID int64,
	) (*domain.User, error)

	UpdateProfile(
		ctx context.Context,
		userID int64,
		expectedPasswordHash string,
		expectedEmail string,
		changes domain.ProfileChanges,
	) (*domain.User, error)

	DeleteAccount(
		ctx context.Context,
		userID int64,
		expectedPasswordHash string,
	) error
}

type AccountPasswordVerifier interface {
	Verify(
		password string,
		encodedHash string,
	) (bool, error)
}

type UpdateProfileInput struct {
	Changes         domain.ProfileChanges
	CurrentPassword string
}

type AccountService struct {
	noticeSender notification.EmailSender
	repository   AccountRepository
	verifier     AccountPasswordVerifier
	validate     *validator.Validate
}

func NewAccountService(
	repository AccountRepository,
	verifier AccountPasswordVerifier,
) *AccountService {

	return &AccountService{
		repository: repository,
		verifier:   verifier,
		validate:   validator.New(),
	}
}

func (s *AccountService) UpdateProfile(
	ctx context.Context,
	userID int64,
	input UpdateProfileInput,
) (*domain.User, error) {

	changes := input.Changes

	if changes.Email == nil &&
		!changes.PhoneNumberPresent {

		return nil, domain.ErrInvalidProfileUpdate
	}

	if changes.Email != nil {

		email := strings.ToLower(
			strings.TrimSpace(*changes.Email),
		)

		if err := s.validate.Var(
			email,
			"required,email,max=254",
		); err != nil {

			return nil, domain.ErrInvalidProfileUpdate
		}

		changes.Email = &email
	}

	if changes.PhoneNumberPresent &&
		changes.PhoneNumber != nil {

		phone := strings.TrimSpace(
			*changes.PhoneNumber,
		)

		if err := s.validate.Var(
			phone,
			"required,e164",
		); err != nil {

			return nil, domain.ErrInvalidProfileUpdate
		}

		changes.PhoneNumber = &phone
	}

	user, err := s.getActiveAccount(
		ctx,
		userID,
	)

	if err != nil {
		return nil, err
	}

	if changes.Email != nil &&
		*changes.Email != user.Email {

		if err := s.confirmPassword(ctx,
			input.CurrentPassword,
			user.PasswordHash,
		); err != nil {

			return nil, err
		}
	}

	updated, err := s.repository.UpdateProfile(
		ctx,
		userID,
		user.PasswordHash,
		user.Email,
		changes,
	)
	if err == nil && updated.Email != user.Email {
		securityNotice(ctx, s.noticeSender, user, "Email address changed")
	}
	return updated, err
}

func (s *AccountService) DeleteAccount(
	ctx context.Context,
	userID int64,
	currentPassword string,
) error {

	user, err := s.getActiveAccount(
		ctx,
		userID,
	)

	if err != nil {
		return err
	}

	if err := s.confirmPassword(ctx,
		currentPassword,
		user.PasswordHash,
	); err != nil {

		return err
	}

	err = s.repository.DeleteAccount(
		ctx,
		userID,
		user.PasswordHash,
	)
	if err == nil {
		securityNotice(ctx, s.noticeSender, user, "Account deleted")
	}
	return err
}

func (s *AccountService) getActiveAccount(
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

	return user, nil
}

func (s *AccountService) confirmPassword(
	ctx context.Context,
	password string,
	passwordHash string,
) error {

	if password == "" {
		return domain.ErrCurrentPasswordRequired
	}

	if len([]rune(password)) > 128 {
		return domain.ErrIncorrectCurrentPassword
	}

	valid, err := verifyPassword(ctx, s.verifier,
		password,
		passwordHash,
	)

	if err != nil {
		return fmt.Errorf(
			"verify current password: %w",
			err,
		)
	}

	if !valid {
		return domain.ErrIncorrectCurrentPassword
	}

	return nil
}

func (s *AccountService) ConfigureSecurityNotices(sender notification.EmailSender) {
	s.noticeSender = sender
}
