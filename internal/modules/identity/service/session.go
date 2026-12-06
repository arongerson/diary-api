package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"diary-api/internal/modules/identity/domain"
)

type SessionWriter interface {
	Create(
		ctx context.Context,
		session *domain.Session,
	) error
}

type RefreshTokenGenerator interface {
	Generate() (string, []byte, error)
}

type SessionInput struct {
	UserID               int64
	UserAgent            *string
	IPAddress            *string
	ExpectedPasswordHash string
}

type SessionResult struct {
	SessionID    int64
	FamilyID     int64
	RefreshToken string
	ExpiresAt    time.Time
}

type SessionService struct {
	sessions SessionWriter
	tokens   RefreshTokenGenerator
	ttl      time.Duration
}

func NewSessionService(
	sessions SessionWriter,
	tokens RefreshTokenGenerator,
	ttl time.Duration,
) (*SessionService, error) {
	if ttl <= 0 {
		return nil, errors.New(
			"invalid refresh token lifetime",
		)
	}

	return &SessionService{
		sessions: sessions,
		tokens:   tokens,
		ttl:      ttl,
	}, nil
}

func (s *SessionService) CreateSession(
	ctx context.Context,
	input SessionInput,
) (*SessionResult, error) {
	if input.UserID <= 0 {
		return nil, domain.ErrInvalidCredentials
	}

	token, hash, err := s.tokens.Generate()

	if err != nil {
		return nil, fmt.Errorf(
			"generate refresh token: %w",
			err,
		)
	}

	expiresAt := time.Now().UTC().Add(s.ttl)

	session := &domain.Session{
		UserID:               input.UserID,
		RefreshTokenHash:     hash,
		UserAgent:            input.UserAgent,
		IPAddress:            input.IPAddress,
		ExpiresAt:            expiresAt,
		ExpectedPasswordHash: input.ExpectedPasswordHash,
	}

	if err := s.sessions.Create(ctx, session); err != nil {
		return nil, fmt.Errorf(
			"persist authentication session: %w",
			err,
		)
	}

	return &SessionResult{
		SessionID:    session.ID,
		FamilyID:     session.FamilyID,
		RefreshToken: token,
		ExpiresAt:    expiresAt,
	}, nil
}
