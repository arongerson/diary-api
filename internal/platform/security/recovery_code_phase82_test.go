package security

import (
	"bytes"
	"strings"
	"testing"
)

func TestPhase82RecoveryCodes(t *testing.T) {
	t.Setenv("RECOVERY_CODE_SECRET", strings.Repeat("ab", 32))
	m := NewRecoveryCodeManager()
	codes, err := m.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != 10 {
		t.Fatal("expected ten codes")
	}
	seen := map[string]bool{}
	for _, c := range codes {
		if len(c.Plaintext) != 35 || len(c.Hash) != 32 || seen[c.Plaintext] {
			t.Fatal("invalid or duplicate code")
		}
		seen[c.Plaintext] = true
		h, err := m.Hash(strings.ToLower(strings.ReplaceAll(c.Plaintext, "-", "")))
		if err != nil || !bytes.Equal(h, c.Hash) {
			t.Fatal("normalization failed")
		}
	}
	if _, err := m.Hash("A19F-83C2-7B4D-90E6"); err == nil {
		t.Fatal("legacy code accepted")
	}
	t.Setenv("RECOVERY_CODE_SECRET", strings.Repeat("cd", 32))
	h, err := m.Hash(codes[0].Plaintext)
	if err != nil || bytes.Equal(h, codes[0].Hash) {
		t.Fatal("key separation failed")
	}
	t.Setenv("RECOVERY_CODE_SECRET", "")
	if _, err := m.Hash(codes[0].Plaintext); err == nil {
		t.Fatal("missing key accepted")
	}
}
