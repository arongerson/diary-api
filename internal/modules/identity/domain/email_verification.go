package domain

import "time"

const (
	EmailVerificationTTL         = 10 * time.Minute
	EmailVerificationResendDelay = time.Minute
	EmailVerificationMaxAttempts = 5
	EmailVerificationHourlyLimit = 5
)

type EmailVerificationCode struct {
	UserID               int64
	ExpectedEmail        string
	ExpectedPasswordHash string
	CodeHash             []byte
	ExpiresAt            time.Time
}
