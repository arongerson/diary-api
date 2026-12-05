package storage

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
)

var (
	ErrInvalidKey = errors.New(
		"invalid storage key",
	)

	ErrInvalidSizeLimit = errors.New(
		"invalid storage size limit",
	)

	ErrSizeLimitExceeded = errors.New(
		"storage size limit exceeded",
	)

	ErrEmptyObject = errors.New(
		"cannot store an empty object",
	)

	ErrObjectNotFound = errors.New(
		"storage object not found",
	)

	ErrObjectAlreadyExists = errors.New(
		"storage object already exists",
	)
)

type ObjectInfo struct {
	Key       string
	SizeBytes int64
}

type Storage interface {
	Save(
		ctx context.Context,
		key string,
		source io.Reader,
		maxBytes int64,
	) (ObjectInfo, error)

	Open(
		ctx context.Context,
		key string,
	) (io.ReadSeekCloser, error)

	Delete(
		ctx context.Context,
		key string,
	) error
}

func GenerateKey() (string, error) {

	randomBytes := make([]byte, 16)

	if _, err := rand.Read(randomBytes); err != nil {
		return "", err
	}

	return hex.EncodeToString(randomBytes), nil
}

func ValidateKey(key string) error {

	if len(key) != 32 {
		return ErrInvalidKey
	}

	for _, character := range key {

		isDigit := character >= '0' &&
			character <= '9'

		isHexLetter := character >= 'a' &&
			character <= 'f'

		if !isDigit && !isHexLetter {
			return ErrInvalidKey
		}
	}

	return nil
}
