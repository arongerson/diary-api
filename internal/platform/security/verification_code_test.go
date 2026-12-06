package security

import (
	"bytes"
	"testing"
)

func TestVerificationCodeManager(t *testing.T) {

	manager, err := NewVerificationCodeManager(
		bytes.Repeat([]byte{42}, 32),
	)

	if err != nil {
		t.Fatal(err)
	}

	t.Run("generate_six_digit_code", func(t *testing.T) {

		for i := 0; i < 100; i++ {

			code, err := manager.Generate()

			if err != nil {
				t.Fatal(err)
			}

			if len(code) != 6 {
				t.Fatalf("invalid code length: %q", code)
			}

			for _, character := range code {

				if character < '0' || character > '9' {
					t.Fatalf("invalid code: %q", code)
				}
			}
		}
	})

	t.Run("verify_correct_code", func(t *testing.T) {

		hash := manager.Hash(
			1,
			"PASSWORD_RESET",
			"012345",
		)

		if !manager.Verify(
			1,
			"PASSWORD_RESET",
			"012345",
			hash,
		) {

			t.Fatal("correct code rejected")
		}
	})

	t.Run("reject_wrong_code", func(t *testing.T) {

		hash := manager.Hash(
			1,
			"PASSWORD_RESET",
			"012345",
		)

		if manager.Verify(
			1,
			"PASSWORD_RESET",
			"654321",
			hash,
		) {

			t.Fatal("incorrect code accepted")
		}
	})

	t.Run("bind_code_to_user_and_purpose", func(t *testing.T) {

		hash := manager.Hash(
			1,
			"PASSWORD_RESET",
			"012345",
		)

		if manager.Verify(
			2,
			"PASSWORD_RESET",
			"012345",
			hash,
		) {

			t.Fatal("code accepted for different user")
		}

		if manager.Verify(
			1,
			"EMAIL_VERIFICATION",
			"012345",
			hash,
		) {

			t.Fatal("code accepted for different purpose")
		}
	})

	t.Run("reject_short_secret", func(t *testing.T) {

		_, err := NewVerificationCodeManager(
			[]byte("short"),
		)

		if err == nil {
			t.Fatal("short secret accepted")
		}
	})
}
