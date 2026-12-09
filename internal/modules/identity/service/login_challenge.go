package service

import (
	"context"
	"diary-api/internal/platform/notification"
	"time"

	"diary-api/internal/modules/identity/domain"
)

type LoginChallengeRepository interface {
	CreateChallenge(
		ctx context.Context,
		userID int64,
		expectedPasswordHash string,
		tokenHash []byte,
	) error

	CompleteChallenge(
		ctx context.Context,
		tokenHash []byte,
		factor domain.SecondFactor,
		session *domain.Session,
	) (*domain.User, error)
}

type LoginChallengeService struct {
	noticeSender notification.EmailSender
	repository   LoginChallengeRepository
	tokens       LoginChallengeTokenManager
	access       AccessTokenIssuer
	refreshTTL   time.Duration
}

type LoginChallengeTokenManager interface {
	Generate() (string, []byte, error)
	Hash(token string) ([]byte, error)
}

func NewLoginChallengeService(
	repository LoginChallengeRepository,
	tokens LoginChallengeTokenManager,
	access AccessTokenIssuer,
	refreshTTL time.Duration,
) *LoginChallengeService {

	return &LoginChallengeService{
		repository: repository,
		tokens:     tokens,
		access:     access,
		refreshTTL: refreshTTL,
	}
}

func (s *LoginChallengeService) IssueChallenge(
	ctx context.Context,
	userID int64,
	expectedPasswordHash string,
) (string, error) {

	token, hash, err := s.tokens.Generate()

	if err != nil {
		return "", err
	}

	err = s.repository.CreateChallenge(
		ctx,
		userID,
		expectedPasswordHash,
		hash,
	)

	if err != nil {
		return "", err
	}

	return token, nil
}

func (s *LoginChallengeService) Verify(
	ctx context.Context,
	challengeToken string,
	factor domain.SecondFactor,
	userAgent *string,
	ipAddress *string,
) (*LoginResult, error) {

	if challengeToken == "" ||
		len(challengeToken) > 256 {

		return nil, domain.ErrInvalidLoginChallenge
	}

	if err := factor.Validate(); err != nil {
		return nil, err
	}

	challengeHash, err := s.tokens.Hash(
		challengeToken,
	)

	if err != nil {
		return nil, domain.ErrInvalidLoginChallenge
	}

	refreshToken, refreshHash, err :=
		s.tokens.Generate()

	if err != nil {
		return nil, err
	}

	session := &domain.Session{
		RefreshTokenHash: refreshHash,
		UserAgent:        userAgent,
		IPAddress:        ipAddress,
		ExpiresAt: time.Now().UTC().Add(
			s.refreshTTL,
		),
	}

	user, err := s.repository.CompleteChallenge(
		ctx,
		challengeHash,
		factor,
		session,
	)

	if err != nil {
		return nil, err
	}

	if factor.UsesRecoveryCode() {
		securityNotice(ctx, s.noticeSender, user, "Recovery code used to sign in")
	}
	accessToken, err := s.access.GenerateAccessToken(
		user.ID,
		session.FamilyID,
	)

	if err != nil {
		return nil, err
	}

	return &LoginResult{
		User:         user,
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    s.access.ExpiresIn(),
	}, nil
}

func (s *LoginChallengeService) ConfigureSecurityNotices(sender notification.EmailSender) {
	s.noticeSender = sender
}
