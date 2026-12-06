package domain

import "time"

type Session struct {
	ID                   int64
	FamilyID             int64
	UserID               int64
	RefreshTokenHash     []byte
	UserAgent            *string
	IPAddress            *string
	ExpiresAt            time.Time
	ConsumedAt           *time.Time
	RevokedAt            *time.Time
	CreatedAt            time.Time
	ExpectedPasswordHash string
}

type RefreshAttempt struct {
	CurrentTokenHash []byte
	NewTokenHash     []byte
}

type RefreshIdentity struct {
	UserID   int64
	FamilyID int64
}

type SessionInfo struct {
	ID              int64
	UserAgent       *string
	IPAddress       *string
	CreatedAt       time.Time
	ExpiresAt       time.Time
	LastRefreshedAt time.Time
}
