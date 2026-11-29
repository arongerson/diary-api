package domain

import "time"

type User struct {
	ID                  int64
	Username            string
	PasswordHash        string
	Email               string
	PhoneNumber         *string
	Locked              bool
	LockedUntil         *time.Time
	FailedLoginAttempts int
	EmailVerified       bool
	PhoneVerified       bool
	TwoFactorEnabled    bool
	LastLoginAt         *time.Time
	CreatedAt           time.Time
	UpdatedAt           time.Time
}
