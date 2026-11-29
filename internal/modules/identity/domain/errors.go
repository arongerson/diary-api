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
)
