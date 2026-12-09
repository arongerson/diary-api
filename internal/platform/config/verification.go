package config

import (
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type VerificationConfig struct {
	SMTPHost     string
	SMTPPort     int
	SMTPFrom     string
	CodeSecret   []byte
	SMTPTLSMode  string
	SMTPUsername string
	SMTPPassword string
}

func LoadVerificationConfig() (
	VerificationConfig,
	error,
) {

	cfg := VerificationConfig{
		SMTPHost: os.Getenv("SMTP_HOST"),
		SMTPFrom: os.Getenv("SMTP_FROM"),
	}

	if cfg.SMTPHost == "" {
		cfg.SMTPHost = "127.0.0.1"
	}

	if cfg.SMTPFrom == "" {
		cfg.SMTPFrom = "no-reply@diary.local"
	}

	port := os.Getenv("SMTP_PORT")

	if port == "" {
		port = "1025"
	}

	value, err := strconv.Atoi(port)

	if err != nil || value < 1 || value > 65535 {
		return cfg, fmt.Errorf("invalid SMTP_PORT")
	}

	cfg.SMTPPort = value
	cfg.SMTPTLSMode = strings.ToLower(strings.TrimSpace(os.Getenv("SMTP_TLS_MODE")))
	if cfg.SMTPTLSMode == "" {
		cfg.SMTPTLSMode = "none"
	}
	cfg.SMTPUsername = os.Getenv("SMTP_USERNAME")
	cfg.SMTPPassword = os.Getenv("SMTP_PASSWORD")
	if cfg.SMTPTLSMode != "none" && cfg.SMTPTLSMode != "starttls" && cfg.SMTPTLSMode != "implicit" {
		return cfg, fmt.Errorf("invalid SMTP_TLS_MODE")
	}
	if (cfg.SMTPUsername == "") != (cfg.SMTPPassword == "") {
		return cfg, fmt.Errorf("SMTP credentials must be supplied together")
	}
	if cfg.SMTPTLSMode == "none" && cfg.SMTPUsername != "" {
		return cfg, fmt.Errorf("SMTP credentials require TLS")
	}

	secret := strings.TrimSpace(
		os.Getenv("VERIFICATION_CODE_SECRET"),
	)

	cfg.CodeSecret, err = hex.DecodeString(secret)

	if err != nil || len(cfg.CodeSecret) < 32 {
		return cfg, fmt.Errorf(
			"VERIFICATION_CODE_SECRET must contain " +
				"at least 32 hexadecimal-encoded bytes",
		)
	}

	return cfg, nil
}
