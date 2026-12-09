package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"diary-api/internal/modules/identity/domain"
)

type LoginRepository interface {
	FindForLogin(
		ctx context.Context,
		identifier string,
	) (*domain.User, error)

	ApplyLoginAttempt(
		ctx context.Context,
		attempt domain.LoginAttempt,
	) (*domain.User, error)
}

type LoginPasswordHasher interface {
	Hash(password string) (string, error)

	Verify(
		password string,
		encodedHash string,
	) (bool, error)
}

type AccessTokenIssuer interface {
	GenerateAccessToken(
		userID int64,
		sessionID int64,
	) (string, error)

	ExpiresIn() int64
}

type SessionCreator interface {
	CreateSession(
		ctx context.Context,
		input SessionInput,
	) (*SessionResult, error)
}

type LoginInput struct {
	Identifier string
	Password   string
	UserAgent  *string
	IPAddress  *string
}

type LoginResult struct {
	User              *domain.User
	AccessToken       string
	RefreshToken      string
	ExpiresIn         int64
	TwoFactorRequired bool
	ChallengeToken    string
}

type LoginChallengeIssuer interface {
	IssueChallenge(
		ctx context.Context,
		userID int64,
		expectedPasswordHash string,
	) (string, error)
}

type LoginService struct {
	users      LoginRepository
	hasher     LoginPasswordHasher
	tokens     AccessTokenIssuer
	sessions   SessionCreator
	dummyHash  string
	challenges LoginChallengeIssuer
}

func NewLoginService(
	users LoginRepository,
	hasher LoginPasswordHasher,
	tokens AccessTokenIssuer,
	sessions SessionCreator,
) (*LoginService, error) {
	dummyHash, err := hasher.Hash(
		"dummy-password-not-associated-with-an-account",
	)

	if err != nil {
		return nil, fmt.Errorf(
			"generate dummy password hash: %w",
			err,
		)
	}

	if sessions == nil {
		return nil, errors.New(
			"session creator is required",
		)
	}

	return &LoginService{
		users:     users,
		hasher:    hasher,
		tokens:    tokens,
		sessions:  sessions,
		dummyHash: dummyHash,
	}, nil
}

func (s *LoginService) Login(
	ctx context.Context,
	input LoginInput,
) (*LoginResult, error) {
	identifier := strings.TrimSpace(input.Identifier)

	user, err := s.users.FindForLogin(
		ctx,
		identifier,
	)

	if errors.Is(err, domain.ErrUserNotFound) {
		// Reduce timing differences between existing
		// and nonexistent accounts.
		if _, err := verifyPassword(ctx, s.hasher,
			input.Password,
			s.dummyHash,
		); err != nil {
			return nil, fmt.Errorf(
				"dummy password verification: %w", err,
			)
		}

		return nil, domain.ErrInvalidCredentials
	}

	if err != nil {
		return nil, fmt.Errorf("find login account: %w", err)
	}

	valid, err := verifyPassword(ctx, s.hasher,
		input.Password,
		user.PasswordHash,
	)

	if err != nil {
		return nil, fmt.Errorf("verify password: %w", err)
	}

	authenticatedUser, err := s.users.ApplyLoginAttempt(
		ctx,
		domain.LoginAttempt{
			UserID:               user.ID,
			ExpectedPasswordHash: user.PasswordHash,
			PasswordValid:        valid,
		},
	)

	if errors.Is(err, domain.ErrTwoFactorRequired) &&
		valid &&
		s.challenges != nil {

		challenge, challengeErr :=
			s.challenges.IssueChallenge(
				ctx,
				user.ID,
				user.PasswordHash,
			)

		if challengeErr != nil {

			switch {
			case errors.Is(
				challengeErr,
				domain.ErrAccountChanged,
			),
				errors.Is(
					challengeErr,
					domain.ErrAccountLocked,
				),
				errors.Is(
					challengeErr,
					domain.ErrUserNotFound,
				):

				return nil, domain.ErrInvalidCredentials

			default:
				return nil, challengeErr
			}
		}

		return &LoginResult{
			TwoFactorRequired: true,
			ChallengeToken:    challenge,
			ExpiresIn: int64(
				domain.LoginChallengeTTL.Seconds(),
			),
		}, nil
	}

	if err != nil {
		switch {
		case errors.Is(err, domain.ErrUserNotFound),
			errors.Is(err, domain.ErrAccountChanged),
			errors.Is(err, domain.ErrAccountLocked),
			errors.Is(err, domain.ErrInvalidCredentials):

			return nil, domain.ErrInvalidCredentials

		default:
			return nil, fmt.Errorf(
				"apply login attempt: %w", err,
			)
		}
	}

	if !valid {
		return nil, domain.ErrInvalidCredentials
	}

	session, err := s.sessions.CreateSession(
		ctx,
		SessionInput{
			UserID:               authenticatedUser.ID,
			UserAgent:            input.UserAgent,
			IPAddress:            input.IPAddress,
			ExpectedPasswordHash: authenticatedUser.PasswordHash,
		},
	)

	if err != nil {

		switch {

		case errors.Is(err, domain.ErrTwoFactorRequired):
			return nil, domain.ErrTwoFactorRequired

		case errors.Is(err, domain.ErrAccountChanged),
			errors.Is(err, domain.ErrAccountLocked),
			errors.Is(err, domain.ErrUserNotFound),
			errors.Is(err, domain.ErrInvalidCredentials):

			return nil, domain.ErrInvalidCredentials

		default:
			return nil, fmt.Errorf(
				"create login session: %w",
				err,
			)
		}
	}

	token, err := s.tokens.GenerateAccessToken(
		authenticatedUser.ID,
		session.FamilyID,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"generate access token: %w",
			err,
		)
	}

	return &LoginResult{
		User:         authenticatedUser,
		AccessToken:  token,
		RefreshToken: session.RefreshToken,
		ExpiresIn:    s.tokens.ExpiresIn(),
	}, nil
}

func (s *LoginService) ConfigureChallenges(
	issuer LoginChallengeIssuer,
) {
	s.challenges = issuer
}
