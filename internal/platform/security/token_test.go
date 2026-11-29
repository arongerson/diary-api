package security

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testSecret = "test-only-secret-at-least-32-bytes-long"

func TestTokenManager(t *testing.T) {
	manager, err := NewTokenManager(
		testSecret,
		"diary-api",
		"diary-client",
		15*time.Minute,
	)

	if err != nil {
		t.Fatal(err)
	}

	token, err := manager.GenerateAccessToken(42, 7)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("valid token", func(t *testing.T) {
		identity, err := manager.ValidateAccessToken(token)

		if err != nil {
			t.Fatal(err)
		}

		if identity.UserID != 42 {
			t.Fatal("incorrect user ID")
		}

		if identity.SessionID != 7 {
			t.Fatal("incorrect session ID")
		}
	})

	t.Run("invalid user ID", func(t *testing.T) {
		if _, err := manager.GenerateAccessToken(0, 7); err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("unique tokens", func(t *testing.T) {
		second, err := manager.GenerateAccessToken(42, 7)

		if err != nil {
			t.Fatal(err)
		}

		if token == second {
			t.Fatal("tokens should be unique")
		}
	})

	t.Run("wrong signing key", func(t *testing.T) {
		other, err := NewTokenManager(
			strings.Repeat("x", 32),
			"diary-api",
			"diary-client",
			15*time.Minute,
		)

		if err != nil {
			t.Fatal(err)
		}

		_, err = other.ValidateAccessToken(token)

		if !errors.Is(err, ErrInvalidToken) {
			t.Fatal("expected invalid token")
		}
	})

	t.Run("wrong audience", func(t *testing.T) {
		other, err := NewTokenManager(
			testSecret,
			"diary-api",
			"another-client",
			15*time.Minute,
		)

		if err != nil {
			t.Fatal(err)
		}

		_, err = other.ValidateAccessToken(token)

		if !errors.Is(err, ErrInvalidToken) {
			t.Fatal("expected invalid token")
		}
	})

	t.Run("wrong issuer", func(t *testing.T) {
		other, err := NewTokenManager(
			testSecret,
			"another-api",
			"diary-client",
			15*time.Minute,
		)

		if err != nil {
			t.Fatal(err)
		}

		_, err = other.ValidateAccessToken(token)

		if !errors.Is(err, ErrInvalidToken) {
			t.Fatal("expected invalid token")
		}
	})

	t.Run("malformed token", func(t *testing.T) {
		_, err := manager.ValidateAccessToken("invalid-token")

		if !errors.Is(err, ErrInvalidToken) {
			t.Fatal("expected invalid token")
		}
	})

	t.Run("expired token", func(t *testing.T) {
		now := time.Now().UTC()

		claims := AccessClaims{
			RegisteredClaims: jwt.RegisteredClaims{
				Subject:   "42",
				Issuer:    "diary-api",
				Audience:  jwt.ClaimStrings{"diary-client"},
				IssuedAt:  jwt.NewNumericDate(now.Add(-time.Hour)),
				NotBefore: jwt.NewNumericDate(now.Add(-time.Hour)),
				ExpiresAt: jwt.NewNumericDate(now.Add(-time.Minute)),
				ID:        "expired-token-id",
			},
		}

		expired := jwt.NewWithClaims(
			jwt.SigningMethodHS256,
			claims,
		)

		expired.Header["typ"] = "at+jwt"

		signed, err := expired.SignedString([]byte(testSecret))
		if err != nil {
			t.Fatal(err)
		}

		_, err = manager.ValidateAccessToken(signed)

		if !errors.Is(err, ErrInvalidToken) {
			t.Fatal("expired token was not rejected")
		}
	})

	t.Run("unexpected signing algorithm", func(t *testing.T) {
		unsigned := jwt.NewWithClaims(
			jwt.SigningMethodNone,
			jwt.MapClaims{"sub": "42"},
		)

		unsigned.Header["typ"] = "at+jwt"

		signed, err := unsigned.SignedString(
			jwt.UnsafeAllowNoneSignatureType,
		)

		if err != nil {
			t.Fatal(err)
		}

		_, err = manager.ValidateAccessToken(signed)

		if !errors.Is(err, ErrInvalidToken) {
			t.Fatal("unsigned token was not rejected")
		}
	})

	t.Run("expiration duration", func(t *testing.T) {
		if manager.ExpiresIn() != 900 {
			t.Fatal("expected 900 seconds")
		}
	})
}
