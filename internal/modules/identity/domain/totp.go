package domain

import (
	"errors"
	"time"
)

const TOTPEnrollmentTTL = 15 * time.Minute

var (
	ErrTOTPAlreadyEnabled = errors.New(
		"two-factor authentication is already enabled",
	)

	ErrTOTPSetupRequired = errors.New(
		"two-factor setup is required",
	)

	ErrTOTPSetupExpired = errors.New(
		"two-factor setup has expired",
	)

	ErrInvalidTOTPCode = errors.New(
		"invalid authenticator code",
	)

	ErrTOTPCodeReused = errors.New(
		"authenticator code has already been used",
	)

	ErrTOTPRateLimited = errors.New(
		"too many authenticator verification attempts",
	)
)

const (
	LoginChallengeTTL         = 5 * time.Minute
	LoginChallengeMaxAttempts = 5
	TOTPAttemptWindow         = 15 * time.Minute
)

var ErrInvalidLoginChallenge = errors.New(
	"invalid or expired login challenge",
)
