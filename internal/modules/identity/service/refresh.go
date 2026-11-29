package service

import (
	"context"
	"errors"
	"fmt"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/platform/security"
)

type SessionRotator interface {
	Rotate(
		ctx context.Context,
		attempt domain.RefreshAttempt,
	) (domain.RefreshIdentity, error)
}

type RefreshTokenCodec interface {
	Generate() (string, []byte, error)
	Hash(token string) ([]byte, error)
}

type RefreshResult struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int64
}

type RefreshService struct {
	sessions SessionRotator
	refresh  RefreshTokenCodec
	access   AccessTokenIssuer
}

func NewRefreshService(
	sessions SessionRotator,
	refresh RefreshTokenCodec,
	access AccessTokenIssuer,
) *RefreshService {
	return &RefreshService{
		sessions: sessions,
		refresh:  refresh,
		access:   access,
	}
}

func (s *RefreshService) Refresh(
	ctx context.Context,
	token string,
) (*RefreshResult, error) {
	currentHash, err := s.refresh.Hash(token)

	if errors.Is(err, security.ErrInvalidRefreshToken) {
		return nil, domain.ErrInvalidRefreshToken
	}

	if err != nil {
		return nil, fmt.Errorf(
			"hash refresh token: %w", err,
		)
	}

	newToken, newHash, err := s.refresh.Generate()

	if err != nil {
		return nil, fmt.Errorf(
			"generate replacement token: %w", err,
		)
	}

	identity, err := s.sessions.Rotate(
		ctx,
		domain.RefreshAttempt{
			CurrentTokenHash: currentHash,
			NewTokenHash:     newHash,
		},
	)

	if err != nil {
		return nil, fmt.Errorf(
			"rotate refresh token: %w", err,
		)
	}

	accessToken, err := s.access.GenerateAccessToken(
		identity.UserID,
		identity.FamilyID,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"generate refreshed access token: %w", err,
		)
	}

	return &RefreshResult{
		AccessToken:  accessToken,
		RefreshToken: newToken,
		ExpiresIn:    s.access.ExpiresIn(),
	}, nil
}
