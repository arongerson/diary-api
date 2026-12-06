package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
)

type SecretCipher struct {
	aead cipher.AEAD
}

func NewSecretCipher(key []byte) (*SecretCipher, error) {

	if len(key) != 32 {
		return nil, errors.New(
			"secret encryption requires a 32-byte key",
		)
	}

	block, err := aes.NewCipher(key)

	if err != nil {
		return nil, err
	}

	aead, err := cipher.NewGCM(block)

	if err != nil {
		return nil, err
	}

	return &SecretCipher{
		aead: aead,
	}, nil
}

func (c *SecretCipher) Encrypt(
	userID int64,
	plaintext string,
) ([]byte, error) {

	if userID <= 0 || plaintext == "" {
		return nil, errors.New(
			"invalid secret encryption input",
		)
	}

	nonce := make([]byte, c.aead.NonceSize())

	if _, err := io.ReadFull(
		rand.Reader,
		nonce,
	); err != nil {

		return nil, err
	}

	aad := []byte(
		fmt.Sprintf("diary:totp:v1:%d", userID),
	)

	return c.aead.Seal(
		nonce,
		nonce,
		[]byte(plaintext),
		aad,
	), nil
}

func (c *SecretCipher) Decrypt(
	userID int64,
	encrypted []byte,
) (string, error) {

	nonceSize := c.aead.NonceSize()

	if userID <= 0 ||
		len(encrypted) < nonceSize+c.aead.Overhead() {

		return "", errors.New(
			"invalid encrypted secret",
		)
	}

	nonce := encrypted[:nonceSize]
	ciphertext := encrypted[nonceSize:]

	aad := []byte(
		fmt.Sprintf("diary:totp:v1:%d", userID),
	)

	plaintext, err := c.aead.Open(
		nil,
		nonce,
		ciphertext,
		aad,
	)

	if err != nil {
		return "", fmt.Errorf(
			"decrypt secret: %w",
			err,
		)
	}

	return string(plaintext), nil
}
