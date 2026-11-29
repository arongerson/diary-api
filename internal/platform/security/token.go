package security

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var ErrInvalidToken = errors.New("invalid access token")

type TokenManager struct {
	secret   []byte
	issuer   string
	audience string
	ttl      time.Duration
}

type AccessClaims struct {
	SessionID int64 `json:"sid"`
	jwt.RegisteredClaims
}

type AuthenticatedIdentity struct {
	UserID    int64
	SessionID int64
}

func NewTokenManager(
	secret string,
	issuer string,
	audience string,
	ttl time.Duration,
) (*TokenManager, error) {
	if len(secret) < 32 {
		return nil, errors.New("JWT secret is too short")
	}

	if issuer == "" || audience == "" || ttl <= 0 {
		return nil, errors.New("invalid JWT configuration")
	}

	return &TokenManager{
		secret:   []byte(secret),
		issuer:   issuer,
		audience: audience,
		ttl:      ttl,
	}, nil
}

func (m *TokenManager) GenerateAccessToken(
	userID int64,
	sessionID int64,
) (string, error) {
	if userID <= 0 || sessionID <= 0 {
		return "", errors.New(
			"invalid user or session ID",
		)
	}

	tokenID := make([]byte, 16)

	if _, err := rand.Read(tokenID); err != nil {
		return "", fmt.Errorf(
			"generate token ID: %w",
			err,
		)
	}

	now := time.Now().UTC()

	claims := AccessClaims{
		SessionID: sessionID,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject: strconv.FormatInt(userID, 10),
			Issuer:  m.issuer,
			Audience: jwt.ClaimStrings{
				m.audience,
			},
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(
				now.Add(m.ttl),
			),
			ID: hex.EncodeToString(tokenID),
		},
	}

	token := jwt.NewWithClaims(
		jwt.SigningMethodHS256,
		claims,
	)

	token.Header["typ"] = "at+jwt"

	return token.SignedString(m.secret)
}

func (m *TokenManager) ValidateAccessToken(
	tokenString string,
) (AuthenticatedIdentity, error) {
	empty := AuthenticatedIdentity{}

	if len(tokenString) > 4096 {
		return empty, ErrInvalidToken
	}

	claims := &AccessClaims{}

	token, err := jwt.ParseWithClaims(
		tokenString,
		claims,
		func(token *jwt.Token) (any, error) {
			if token.Header["typ"] != "at+jwt" {
				return nil, ErrInvalidToken
			}

			return m.secret, nil
		},
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithIssuer(m.issuer),
		jwt.WithAudience(m.audience),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
	)

	if err != nil || !token.Valid {
		return empty, ErrInvalidToken
	}

	if claims.IssuedAt == nil ||
		claims.NotBefore == nil ||
		claims.ID == "" ||
		claims.SessionID <= 0 {
		return empty, ErrInvalidToken
	}

	userID, err := strconv.ParseInt(
		claims.Subject,
		10,
		64,
	)

	if err != nil || userID <= 0 {
		return empty, ErrInvalidToken
	}

	return AuthenticatedIdentity{
		UserID:    userID,
		SessionID: claims.SessionID,
	}, nil
}

func (m *TokenManager) ExpiresIn() int64 {
	return int64(m.ttl.Seconds())
}
