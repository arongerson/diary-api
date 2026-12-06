package security

import (
	"bytes"
	"testing"
)

func TestSecretCipher(t *testing.T) {

	cipher, err := NewSecretCipher(
		bytes.Repeat([]byte{42}, 32),
	)

	if err != nil {
		t.Fatal(err)
	}

	const secret = "JBSWY3DPEHPK3PXP"

	t.Run("round_trip", func(t *testing.T) {

		encrypted, err := cipher.Encrypt(1, secret)

		if err != nil {
			t.Fatal(err)
		}

		decrypted, err := cipher.Decrypt(1, encrypted)

		if err != nil {
			t.Fatal(err)
		}

		if decrypted != secret {
			t.Fatal("decrypted secret does not match")
		}
	})

	t.Run("random_nonce", func(t *testing.T) {

		first, err := cipher.Encrypt(1, secret)

		if err != nil {
			t.Fatal(err)
		}

		second, err := cipher.Encrypt(1, secret)

		if err != nil {
			t.Fatal(err)
		}

		if bytes.Equal(first, second) {
			t.Fatal("encryption reused nonce")
		}
	})

	t.Run("wrong_user", func(t *testing.T) {

		encrypted, err := cipher.Encrypt(1, secret)

		if err != nil {
			t.Fatal(err)
		}

		if _, err := cipher.Decrypt(
			2,
			encrypted,
		); err == nil {

			t.Fatal("another user decrypted the secret")
		}
	})

	t.Run("tampered_ciphertext", func(t *testing.T) {

		encrypted, err := cipher.Encrypt(1, secret)

		if err != nil {
			t.Fatal(err)
		}

		encrypted[len(encrypted)-1] ^= 1

		if _, err := cipher.Decrypt(
			1,
			encrypted,
		); err == nil {

			t.Fatal("tampered ciphertext accepted")
		}
	})

	t.Run("invalid_key", func(t *testing.T) {

		if _, err := NewSecretCipher(
			[]byte("short-key"),
		); err == nil {

			t.Fatal("invalid encryption key accepted")
		}
	})

	t.Run("invalid_ciphertext", func(t *testing.T) {

		if _, err := cipher.Decrypt(
			1,
			[]byte("invalid"),
		); err == nil {

			t.Fatal("invalid ciphertext accepted")
		}
	})
}
