package security

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestRefreshTokenManager(t *testing.T) {
	manager := NewRefreshTokenManager()

	t.Run("generate_token", func(t *testing.T) {
		token, hash, err := manager.Generate()

		if err != nil {
			t.Fatal(err)
		}

		if len(token) != 43 {
			t.Fatalf(
				"unexpected token length: %d",
				len(token),
			)
		}

		if len(hash) != 32 {
			t.Fatalf(
				"unexpected hash length: %d",
				len(hash),
			)
		}

		calculated, err := manager.Hash(token)

		if err != nil {
			t.Fatal(err)
		}

		if !bytes.Equal(hash, calculated) {
			t.Fatal("refresh token hashes do not match")
		}
	})

	t.Run("unique_tokens", func(t *testing.T) {
		seen := make(map[string]bool)

		for i := 0; i < 100; i++ {
			token, _, err := manager.Generate()

			if err != nil {
				t.Fatal(err)
			}

			if seen[token] {
				t.Fatal("duplicate refresh token")
			}

			seen[token] = true
		}
	})

	t.Run("different_tokens_different_hashes", func(t *testing.T) {
		_, hash1, err := manager.Generate()

		if err != nil {
			t.Fatal(err)
		}

		_, hash2, err := manager.Generate()

		if err != nil {
			t.Fatal(err)
		}

		if bytes.Equal(hash1, hash2) {
			t.Fatal("unexpected identical hashes")
		}
	})

	t.Run("invalid_tokens", func(t *testing.T) {
		invalid := []string{
			"",
			"invalid-token",
			strings.Repeat("a", 42),
			strings.Repeat("a", 44),
			strings.Repeat("!", 43),
			strings.Repeat("A", 42) + "B",
		}

		for _, token := range invalid {
			_, err := manager.Hash(token)

			if !errors.Is(err, ErrInvalidRefreshToken) {
				t.Errorf(
					"expected invalid refresh token error, got %v",
					err,
				)
			}
		}
	})
}
