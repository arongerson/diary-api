package service

import (
	"context"
	"diary-api/internal/platform/notification"
	"time"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/platform/security"
)

type TOTPEnrollmentRepository interface {
	SaveEnrollment(
		ctx context.Context,
		userID int64,
		expectedPasswordHash string,
		encryptedSecret []byte,
	) error

	Enable(
		ctx context.Context,
		userID int64,
		expectedPasswordHash string,
		code string,
		recoveryCodes []security.RecoveryCode,
	) error

	Disable(
		ctx context.Context,
		userID int64,
		expectedPasswordHash string,
		factor domain.SecondFactor,
	) error

	RegenerateRecoveryCodes(
		ctx context.Context,
		userID int64,
		expectedPasswordHash string,
		totpCode string,
		codes []security.RecoveryCode,
	) error

	CountRecoveryCodes(
		ctx context.Context,
		userID int64,
	) (int64, error)
}

type TOTPService struct {
	noticeSender  notification.EmailSender
	users         UserReader
	repository    TOTPEnrollmentRepository
	verifier      AccountPasswordVerifier
	cipher        *security.SecretCipher
	totp          *security.TOTPManager
	recoveryCodes *security.RecoveryCodeManager
}

func NewTOTPService(
	users UserReader,
	repository TOTPEnrollmentRepository,
	verifier AccountPasswordVerifier,
	cipher *security.SecretCipher,
	totp *security.TOTPManager,
) *TOTPService {

	return &TOTPService{
		users:         users,
		repository:    repository,
		verifier:      verifier,
		cipher:        cipher,
		totp:          totp,
		recoveryCodes: security.NewRecoveryCodeManager(),
	}
}

func (s *TOTPService) Setup(
	ctx context.Context,
	userID int64,
	currentPassword string,
) (*security.TOTPEnrollment, error) {

	user, err := s.confirmAccount(
		ctx,
		userID,
		currentPassword,
	)

	if err != nil {
		return nil, err
	}

	if user.TwoFactorEnabled {
		return nil, domain.ErrTOTPAlreadyEnabled
	}

	enrollment, err := s.totp.Generate(
		user.Username,
	)

	if err != nil {
		return nil, err
	}

	encryptedSecret, err := s.cipher.Encrypt(
		user.ID,
		enrollment.Secret,
	)

	if err != nil {
		return nil, err
	}

	err = s.repository.SaveEnrollment(
		ctx,
		user.ID,
		user.PasswordHash,
		encryptedSecret,
	)

	if err != nil {
		return nil, err
	}

	return enrollment, nil
}

func (s *TOTPService) Enable(
	ctx context.Context,
	userID int64,
	currentPassword string,
	code string,
) ([]string, error) {

	if !validResetCode(code) {
		return nil, domain.ErrInvalidTOTPCode
	}

	user, err := s.confirmAccount(
		ctx,
		userID,
		currentPassword,
	)

	if err != nil {
		return nil, err
	}

	if user.TwoFactorEnabled {
		return nil, domain.ErrTOTPAlreadyEnabled
	}

	codes, err := s.recoveryCodes.Generate()

	if err != nil {
		return nil, err
	}

	err = s.repository.Enable(
		ctx,
		user.ID,
		user.PasswordHash,
		code,
		codes,
	)

	if err != nil {
		return nil, err
	}

	securityNotice(ctx, s.noticeSender, user, "Two-factor authentication enabled")
	return recoveryCodePlaintexts(codes), nil
}

func (s *TOTPService) confirmAccount(
	ctx context.Context,
	userID int64,
	currentPassword string,
) (*domain.User, error) {

	if userID <= 0 {
		return nil, domain.ErrInvalidCredentials
	}

	if currentPassword == "" {
		return nil, domain.ErrCurrentPasswordRequired
	}

	if len([]rune(currentPassword)) > 128 {
		return nil, domain.ErrIncorrectCurrentPassword
	}

	user, err := s.users.FindByID(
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

	valid, err := verifyPassword(ctx, s.verifier,
		currentPassword,
		user.PasswordHash,
	)

	if err != nil {
		return nil, err
	}

	if !valid {
		return nil, domain.ErrIncorrectCurrentPassword
	}

	return user, nil
}

func (s *TOTPService) Disable(
	ctx context.Context,
	userID int64,
	currentPassword string,
	factor domain.SecondFactor,
) error {

	if err := factor.Validate(); err != nil {
		return err
	}

	user, err := s.confirmAccount(
		ctx,
		userID,
		currentPassword,
	)

	if err != nil {
		return err
	}

	if !user.TwoFactorEnabled {
		return domain.ErrTOTPNotEnabled
	}

	err = s.repository.Disable(
		ctx,
		userID,
		user.PasswordHash,
		factor,
	)
	if err == nil {
		securityNotice(ctx, s.noticeSender, user, "Two-factor authentication disabled")
	}
	return err
}

func recoveryCodePlaintexts(
	codes []security.RecoveryCode,
) []string {

	result := make(
		[]string,
		0,
		len(codes),
	)

	for _, code := range codes {
		result = append(
			result,
			code.Plaintext,
		)
	}

	return result
}

func (s *TOTPService) RegenerateRecoveryCodes(
	ctx context.Context,
	userID int64,
	currentPassword string,
	totpCode string,
) ([]string, error) {

	if totpCode == "" {
		return nil, domain.ErrTOTPRequired
	}

	user, err := s.confirmAccount(
		ctx,
		userID,
		currentPassword,
	)

	if err != nil {
		return nil, err
	}

	if !user.TwoFactorEnabled {
		return nil, domain.ErrTOTPNotEnabled
	}

	codes, err := s.recoveryCodes.Generate()

	if err != nil {
		return nil, err
	}

	err = s.repository.RegenerateRecoveryCodes(
		ctx,
		user.ID,
		user.PasswordHash,
		totpCode,
		codes,
	)

	if err != nil {
		return nil, err
	}

	securityNotice(ctx, s.noticeSender, user, "Recovery codes regenerated")
	return recoveryCodePlaintexts(codes), nil
}

func (s *TOTPService) CountRecoveryCodes(
	ctx context.Context,
	userID int64,
) (int64, error) {

	if userID <= 0 {
		return 0, domain.ErrInvalidCredentials
	}

	return s.repository.CountRecoveryCodes(
		ctx,
		userID,
	)
}

func (s *TOTPService) ConfigureSecurityNotices(sender notification.EmailSender) {
	s.noticeSender = sender
}
