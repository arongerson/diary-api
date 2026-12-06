package domain

import "errors"

var (
	ErrUserNotFound = errors.New("user not found")

	ErrUserAlreadyExists = errors.New(
		"username or email already exists",
	)

	ErrInvalidCredentials = errors.New(
		"invalid credentials",
	)

	ErrAccountLocked = errors.New(
		"account is locked",
	)

	ErrAccountChanged = errors.New(
		"account state changed during authentication",
	)

	ErrTwoFactorRequired = errors.New(
		"two-factor authentication required",
	)

	ErrInvalidRefreshToken = errors.New(
		"invalid or expired refresh token",
	)

	ErrRefreshTokenReplay = errors.New(
		"refresh token replay detected",
	)

	ErrSessionNotFound = errors.New(
		"session not found",
	)

	ErrInvalidProfileUpdate = errors.New(
		"invalid profile update",
	)

	ErrCurrentPasswordRequired = errors.New(
		"current password is required",
	)

	ErrIncorrectCurrentPassword = errors.New(
		"incorrect current password",
	)

	ErrInvalidNewPassword = errors.New(
		"invalid new password",
	)

	ErrPasswordUnchanged = errors.New(
		"new password must differ from current password",
	)

	ErrInvalidResetCode = errors.New(
		"invalid or expired password reset code",
	)

	ErrResetNotEligible = errors.New(
		"account is not eligible for password reset",
	)

	ErrResetRateLimited = errors.New(
		"password reset rate limit exceeded",
	)

	ErrInvalidEmailVerificationCode = errors.New(
		"invalid or expired email verification code",
	)

	ErrEmailAlreadyVerified = errors.New(
		"email address is already verified",
	)

	ErrEmailVerificationRateLimited = errors.New(
		"email verification rate limit exceeded",
	)

	ErrTOTPRequired = errors.New(
		"two-factor authentication code required",
	)

	ErrTOTPNotEnabled = errors.New(
		"two-factor authentication is not enabled",
	)

	ErrInvalidRecoveryCode = errors.New(
		"invalid or consumed recovery code",
	)

	ErrInvalidSecondFactor = errors.New(
		"exactly one second factor is required",
	)
)
