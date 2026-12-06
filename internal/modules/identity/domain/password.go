package domain

import "time"

const (
	PurposePasswordReset     = "PASSWORD_RESET"
	PurposeEmailVerification = "EMAIL_VERIFICATION"

	ResetCodeTTL     = 10 * time.Minute
	ResetResendDelay = time.Minute
	ResetMaxAttempts = 5
	ResetHourlyLimit = 5
)

type PasswordResetCode struct {
	UserID               int64
	ExpectedEmail        string
	ExpectedPasswordHash string
	CodeHash             []byte
	ExpiresAt            time.Time
}
