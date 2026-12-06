package security

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"math/big"
)

type VerificationCodeManager struct {
	secret []byte
}

func NewVerificationCodeManager(
	secret []byte,
) (*VerificationCodeManager, error) {

	if len(secret) < 32 {
		return nil, fmt.Errorf(
			"verification secret must contain at least 32 bytes",
		)
	}

	return &VerificationCodeManager{
		secret: append([]byte(nil), secret...),
	}, nil
}

func (m *VerificationCodeManager) Generate() (
	string,
	error,
) {

	value, err := rand.Int(
		rand.Reader,
		big.NewInt(1000000),
	)

	if err != nil {
		return "", err
	}

	return fmt.Sprintf("%06d", value.Int64()), nil
}

func (m *VerificationCodeManager) Hash(
	userID int64,
	purpose string,
	code string,
) []byte {

	mac := hmac.New(
		sha256.New,
		m.secret,
	)

	_, _ = fmt.Fprintf(
		mac,
		"v1:%d:%s:%s",
		userID,
		purpose,
		code,
	)

	return mac.Sum(nil)
}

func (m *VerificationCodeManager) Verify(
	userID int64,
	purpose string,
	code string,
	expectedHash []byte,
) bool {

	return hmac.Equal(
		m.Hash(userID, purpose, code),
		expectedHash,
	)
}
