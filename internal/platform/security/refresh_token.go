package security

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
)

const refreshTokenBytes = 32

var ErrInvalidRefreshToken = errors.New(
	"invalid refresh token",
)

type RefreshTokenManager struct{}

func NewRefreshTokenManager() *RefreshTokenManager {
	return &RefreshTokenManager{}
}

func (m *RefreshTokenManager) Generate() (
	string,
	[]byte,
	error,
) {
	randomBytes := make([]byte, refreshTokenBytes)

	if _, err := rand.Read(randomBytes); err != nil {
		return "", nil, fmt.Errorf(
			"generate refresh token: %w",
			err,
		)
	}

	token := base64.RawURLEncoding.EncodeToString(
		randomBytes,
	)

	hash, err := m.Hash(token)

	if err != nil {
		return "", nil, err
	}

	return token, hash, nil
}

func (m *RefreshTokenManager) Hash(
	token string,
) ([]byte, error) {
	if len(token) != 43 {
		return nil, ErrInvalidRefreshToken
	}

	decoded, err := base64.RawURLEncoding.
		Strict().
		DecodeString(token)

	if err != nil || len(decoded) != refreshTokenBytes {
		return nil, ErrInvalidRefreshToken
	}

	if base64.RawURLEncoding.EncodeToString(decoded) != token {
		return nil, ErrInvalidRefreshToken
	}

	hash := sha256.Sum256(decoded)

	return hash[:], nil
}
