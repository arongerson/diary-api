package config

import (
	"encoding/hex"
	"errors"
	"os"
	"strings"
)

type TOTPConfig struct {
	EncryptionKey []byte
	Issuer        string
}

func LoadTOTPConfig() (TOTPConfig, error) {

	key, err := hex.DecodeString(
		strings.TrimSpace(
			os.Getenv("TOTP_ENCRYPTION_KEY"),
		),
	)

	if err != nil || len(key) != 32 {
		return TOTPConfig{}, errors.New(
			"TOTP_ENCRYPTION_KEY must contain 32 hex-encoded bytes",
		)
	}

	issuer := strings.TrimSpace(
		os.Getenv("TOTP_ISSUER"),
	)

	if issuer == "" {
		issuer = "Diary"
	}

	return TOTPConfig{
		EncryptionKey: key,
		Issuer:        issuer,
	}, nil
}
