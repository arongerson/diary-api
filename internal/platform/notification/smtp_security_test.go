package notification

import "testing"

func TestPhase82SMTPConfiguration(t *testing.T) {
	for _, tc := range []struct {
		mode, user, pass string
		valid            bool
	}{
		{"none", "", "", true}, {"none", "user", "pass", false}, {"starttls", "user", "pass", true}, {"implicit", "user", "pass", true}, {"invalid", "", "", false}, {"starttls", "user", "", false},
	} {
		_, err := NewSecureSMTPSender("localhost", 1025, "sender@example.com", tc.mode, tc.user, tc.pass)
		if (err == nil) != tc.valid {
			t.Errorf("mode %s: unexpected error %v", tc.mode, err)
		}
	}
}
