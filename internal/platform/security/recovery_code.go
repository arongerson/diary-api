package security

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
)

const (
	RecoveryCodeCount = 10
	RecoveryCodeBytes = 8
)

var ErrInvalidRecoveryCode = errors.New(
	"invalid recovery code format",
)

type RecoveryCode struct {
	Plaintext string
	Hash      []byte
}

type RecoveryCodeManager struct{}

func NewRecoveryCodeManager() *RecoveryCodeManager {
	return &RecoveryCodeManager{}
}

func (m *RecoveryCodeManager) Generate() (
	[]RecoveryCode,
	error,
) {

	codes := make(
		[]RecoveryCode,
		0,
		RecoveryCodeCount,
	)

	seen := make(map[string]struct{})

	for len(codes) < RecoveryCodeCount {

		randomBytes := make(
			[]byte,
			RecoveryCodeBytes,
		)

		if _, err := rand.Read(randomBytes); err != nil {
			return nil, err
		}

		encoded := strings.ToUpper(
			hex.EncodeToString(randomBytes),
		)

		if _, exists := seen[encoded]; exists {
			continue
		}

		seen[encoded] = struct{}{}

		formatted := encoded[0:4] + "-" +
			encoded[4:8] + "-" +
			encoded[8:12] + "-" +
			encoded[12:16]

		hash, err := m.Hash(formatted)

		if err != nil {
			return nil, err
		}

		codes = append(codes, RecoveryCode{
			Plaintext: formatted,
			Hash:      hash,
		})
	}

	return codes, nil
}

func (m *RecoveryCodeManager) Hash(
	code string,
) ([]byte, error) {

	normalized := strings.ToUpper(
		strings.TrimSpace(code),
	)

	switch len(normalized) {

	case 19:

		if normalized[4] != '-' ||
			normalized[9] != '-' ||
			normalized[14] != '-' {

			return nil, ErrInvalidRecoveryCode
		}

		normalized = strings.ReplaceAll(
			normalized,
			"-",
			"",
		)

	case 16:
		// Also accept codes without separators.

	default:
		return nil, ErrInvalidRecoveryCode
	}

	decoded, err := hex.DecodeString(normalized)

	if err != nil ||
		len(decoded) != RecoveryCodeBytes {

		return nil, ErrInvalidRecoveryCode
	}

	hash := sha256.Sum256(decoded)

	return hash[:], nil
}
