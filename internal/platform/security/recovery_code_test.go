package security

import (
	"bytes"
	"testing"
)

func TestRecoveryCodeManagerGenerate(t *testing.T) {

	manager := NewRecoveryCodeManager()

	codes, err := manager.Generate()

	if err != nil {
		t.Fatal(err)
	}

	if len(codes) != RecoveryCodeCount {
		t.Fatalf(
			"expected %d codes, got %d",
			RecoveryCodeCount,
			len(codes),
		)
	}

	seen := make(map[string]bool)

	for _, code := range codes {

		if len(code.Plaintext) != 19 {
			t.Fatal("invalid recovery code length")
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

	manager := NewRecoveryCodeManager()

	expected, err := manager.Hash(
		"A19F-83C2-7B4D-90E6",
	)

	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		code string
	}{
		{
			name: "lowercase",
			code: "a19f-83c2-7b4d-90e6",
		},
		{
			name: "without separators",
			code: "A19F83C27B4D90E6",
		},
		{
			name: "surrounding whitespace",
			code: " A19F-83C2-7B4D-90E6 ",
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

func TestRecoveryCodeManagerRejectsInvalidCodes(
	t *testing.T,
) {

	manager := NewRecoveryCodeManager()

	tests := []string{
		"",
		"123456",
		"A19F-83C2-7B4D",
		"ZZZZ-83C2-7B4D-90E6",
		"A19F83C27B4D90E",
		"A19F_83C2_7B4D_90E6",
	}

	for _, code := range tests {

		t.Run(code, func(t *testing.T) {

			_, err := manager.Hash(code)

			if err == nil {
				t.Fatal("expected invalid code error")
			}
		})
	}
}
