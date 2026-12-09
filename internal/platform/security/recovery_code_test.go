package security

import (
	"bytes"
	"encoding/hex"
	"regexp"
	"strings"
	"testing"
)

const testRecoverySecret = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

const testRecoveryCode = "A19F83C2-7B4D90E6-3F82A1B9-C4D671E8"

func TestRecoveryCodeManagerGenerate(t *testing.T) {

	t.Setenv("RECOVERY_CODE_SECRET", testRecoverySecret)

	manager := NewRecoveryCodeManager()

	codes, err := manager.Generate()
	if err != nil {
		t.Fatal(err)
	}

	if len(codes) != 10 {
		t.Fatalf("expected 10 codes, got %d", len(codes))
	}

	pattern := regexp.MustCompile(
		`^[0-9A-F]{8}(-[0-9A-F]{8}){3}$`,
	)

	seen := make(map[string]bool)

	for _, code := range codes {

		if len(code.Plaintext) != 35 {
			t.Fatal("invalid recovery code length")
		}

		if !pattern.MatchString(code.Plaintext) {
			t.Fatal("invalid recovery code format")
		}

		raw, err := hex.DecodeString(
			strings.ReplaceAll(code.Plaintext, "-", ""),
		)

		if err != nil {
			t.Fatal(err)
		}

		if len(raw) != 16 {
			t.Fatal("expected 128-bit recovery code")
		}

		if len(code.Hash) != 32 {
			t.Fatal("invalid recovery code hash length")
		}

		if seen[code.Plaintext] {
			t.Fatal("duplicate recovery code")
		}

		seen[code.Plaintext] = true

		hash, err := manager.Hash(code.Plaintext)
		if err != nil {
			t.Fatal(err)
		}

		if !bytes.Equal(hash, code.Hash) {
			t.Fatal("generated hash does not match")
		}
	}
}

func TestRecoveryCodeManagerHash(t *testing.T) {

	t.Setenv("RECOVERY_CODE_SECRET", testRecoverySecret)

	manager := NewRecoveryCodeManager()

	expected, err := manager.Hash(testRecoveryCode)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		code string
	}{
		{
			name: "lowercase",
			code: strings.ToLower(testRecoveryCode),
		},
		{
			name: "without separators",
			code: strings.ReplaceAll(testRecoveryCode, "-", ""),
		},
		{
			name: "surrounding whitespace",
			code: " " + testRecoveryCode + " ",
		},
		{
			name: "original format",
			code: testRecoveryCode,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			actual, err := manager.Hash(tt.code)
			if err != nil {
				t.Fatal(err)
			}

			if !bytes.Equal(expected, actual) {
				t.Fatal("hash mismatch")
			}
		})
	}
}

func TestRecoveryCodeManagerRejectsInvalidCodes(t *testing.T) {

	t.Setenv("RECOVERY_CODE_SECRET", testRecoverySecret)

	manager := NewRecoveryCodeManager()

	tests := []struct {
		name string
		code string
	}{
		{
			name: "empty",
			code: "",
		},
		{
			name: "short numeric code",
			code: "123456",
		},
		{
			name: "legacy formatted 64-bit code",
			code: "A19F-83C2-7B4D-90E6",
		},
		{
			name: "legacy unformatted 64-bit code",
			code: "A19F83C27B4D90E6",
		},
		{
			name: "invalid hexadecimal characters",
			code: "ZZZZ83C2-7B4D90E6-3F82A1B9-C4D671E8",
		},
		{
			name: "missing character",
			code: "A19F83C2-7B4D90E6-3F82A1B9-C4D671E",
		},
		{
			name: "extra character",
			code: "A19F83C2-7B4D90E6-3F82A1B9-C4D671E88",
		},
		{
			name: "invalid separators",
			code: "A19F83C2_7B4D90E6_3F82A1B9_C4D671E8",
		},
		{
			name: "misplaced separators",
			code: "A19F-83C27B4D-90E63F82-A1B9C4D671E8",
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			_, err := manager.Hash(tt.code)

			if err == nil {
				t.Fatal("expected invalid code error")
			}
		})
	}
}

func TestRecoveryCodeManagerDifferentSecrets(t *testing.T) {

	t.Setenv("RECOVERY_CODE_SECRET", testRecoverySecret)

	firstManager := NewRecoveryCodeManager()

	firstHash, err := firstManager.Hash(testRecoveryCode)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("RECOVERY_CODE_SECRET", strings.Repeat("ab", 32))

	secondManager := NewRecoveryCodeManager()

	secondHash, err := secondManager.Hash(testRecoveryCode)
	if err != nil {
		t.Fatal(err)
	}

	if bytes.Equal(firstHash, secondHash) {
		t.Fatal("different secrets produced identical hashes")
	}
}

func TestRecoveryCodeManagerDifferentCodes(t *testing.T) {

	t.Setenv("RECOVERY_CODE_SECRET", testRecoverySecret)

	manager := NewRecoveryCodeManager()

	firstHash, err := manager.Hash(testRecoveryCode)
	if err != nil {
		t.Fatal(err)
	}

	secondHash, err := manager.Hash(
		"A19F83C2-7B4D90E6-3F82A1B9-C4D671E9",
	)

	if err != nil {
		t.Fatal(err)
	}

	if bytes.Equal(firstHash, secondHash) {
		t.Fatal("different recovery codes produced identical hashes")
	}
}

func TestRecoveryCodeManagerInvalidSecret(t *testing.T) {

	tests := []struct {
		name   string
		secret string
	}{
		{
			name:   "missing secret",
			secret: "",
		},
		{
			name:   "secret too short",
			secret: strings.Repeat("ab", 16),
		},
		{
			name:   "secret too long",
			secret: strings.Repeat("ab", 33),
		},
		{
			name:   "invalid hexadecimal secret",
			secret: strings.Repeat("zz", 32),
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			t.Setenv("RECOVERY_CODE_SECRET", tt.secret)

			manager := NewRecoveryCodeManager()

			if _, err := manager.Generate(); err == nil {
				t.Fatal("generation should reject invalid secret")
			}

			if _, err := manager.Hash(testRecoveryCode); err == nil {
				t.Fatal("hashing should reject invalid secret")
			}
		})
	}
}
