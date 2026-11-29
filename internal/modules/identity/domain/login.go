package domain

type LoginAttempt struct {
	UserID               int64
	ExpectedPasswordHash string
	PasswordValid        bool
}
