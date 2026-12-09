package security

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

var ErrInvalidHash = errors.New("invalid password hash")

const (
	memory      uint32 = 64 * 1024
	iterations  uint32 = 3
	parallelism uint8  = 2
	saltLength         = 16
	keyLength   uint32 = 32
)

// Shared across every hasher instance in this process.
var passwordSlots = newPasswordGate(2, 8, 5*time.Second)

type PasswordHasher struct{}

func NewPasswordHasher() *PasswordHasher {
	return &PasswordHasher{}
}

func (h *PasswordHasher) Hash(password string) (string, error) {
	return h.HashContext(context.Background(), password)
}

func (h *PasswordHasher) HashContext(ctx context.Context, password string) (string, error) {
	salt := make([]byte, saltLength)

	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}

	release, err := passwordSlots.acquire(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	hash := argon2.IDKey(
		[]byte(password),
		salt,
		iterations,
		memory,
		parallelism,
		keyLength,
	)

	encodedSalt := base64.RawStdEncoding.EncodeToString(salt)
	encodedHash := base64.RawStdEncoding.EncodeToString(hash)

	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		memory,
		iterations,
		parallelism,
		encodedSalt,
		encodedHash,
	), nil
}

func (h *PasswordHasher) Verify(
	password string,
	encodedHash string,
) (bool, error) {
	return h.VerifyContext(context.Background(), password, encodedHash)
}

func (h *PasswordHasher) VerifyContext(ctx context.Context, password, encodedHash string) (bool, error) {
	if len(encodedHash) > 255 {
		return false, ErrInvalidHash
	}

	parts := strings.Split(encodedHash, "$")

	if len(parts) != 6 ||
		parts[0] != "" ||
		parts[1] != "argon2id" {
		return false, ErrInvalidHash
	}

	var version int

	if _, err := fmt.Sscanf(
		parts[2],
		"v=%d",
		&version,
	); err != nil {
		return false, ErrInvalidHash
	}

	if version != argon2.Version ||
		parts[2] != fmt.Sprintf("v=%d", version) {
		return false, ErrInvalidHash
	}

	var mem uint32
	var iter uint32
	var threads uint8

	if _, err := fmt.Sscanf(
		parts[3],
		"m=%d,t=%d,p=%d",
		&mem,
		&iter,
		&threads,
	); err != nil {
		return false, ErrInvalidHash
	}

	if parts[3] != fmt.Sprintf(
		"m=%d,t=%d,p=%d",
		mem, iter, threads,
	) {
		return false, ErrInvalidHash
	}

	// Bound resource usage before executing Argon2id.
	if mem < 8*uint32(threads) ||
		mem > 128*1024 ||
		iter < 1 ||
		iter > 5 ||
		threads < 1 ||
		threads > 4 {
		return false, ErrInvalidHash
	}

	salt, err := base64.RawStdEncoding.Strict().
		DecodeString(parts[4])

	if err != nil || len(salt) != saltLength {
		return false, ErrInvalidHash
	}

	expectedHash, err := base64.RawStdEncoding.Strict().
		DecodeString(parts[5])

	if err != nil || len(expectedHash) != int(keyLength) {
		return false, ErrInvalidHash
	}

	release, err := passwordSlots.acquire(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	actualHash := argon2.IDKey(
		[]byte(password),
		salt,
		iter,
		mem,
		threads,
		uint32(len(expectedHash)),
	)

	return subtle.ConstantTimeCompare(
		actualHash,
		expectedHash,
	) == 1, nil
}
