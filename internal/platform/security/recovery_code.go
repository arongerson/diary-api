package security

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"strings"
)

const (
	RecoveryCodeCount = 10
	RecoveryCodeBytes = 16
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

		formatted := encoded[0:8] + "-" + encoded[8:16] + "-" + encoded[16:24] + "-" + encoded[24:32]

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

	case 35:

		if normalized[8] != '-' ||
			normalized[17] != '-' ||
			normalized[26] != '-' {

			return nil, ErrInvalidRecoveryCode
		}

		normalized = strings.ReplaceAll(
			normalized,
			"-",
			"",
		)

	case 32:
		// Also accept codes without separators.

	default:
		return nil, ErrInvalidRecoveryCode
	}

	decoded, err := hex.DecodeString(normalized)

	if err != nil ||
		len(decoded) != RecoveryCodeBytes {

		return nil, ErrInvalidRecoveryCode
	}

	key, err := hex.DecodeString(os.Getenv("RECOVERY_CODE_SECRET"))
	if err != nil || len(key) != 32 {
		return nil, errors.New("RECOVERY_CODE_SECRET must contain 32 hex-encoded bytes")
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("diary-recovery-v1:"))
	mac.Write(decoded)
	return mac.Sum(nil), nil
}
