package security

import (
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
)

func TestTOTPManager(t *testing.T) {

	manager, err := NewTOTPManager("Diary")

	if err != nil {
		t.Fatal(err)
	}

	enrollment, err := manager.Generate(
		"test@example.com",
	)

	if err != nil {
		t.Fatal(err)
	}

	t.Run("generate_enrollment", func(t *testing.T) {

		if enrollment.Secret == "" {
			t.Fatal("missing TOTP secret")
		}

		if !strings.HasPrefix(
			enrollment.OTPAuthURL,
			"otpauth://totp/",
		) {

			t.Fatal("invalid enrollment URL")
		}

		if !strings.HasPrefix(
			enrollment.QRCode,
			"data:image/png;base64,",
		) {

			t.Fatal("invalid QR code")
		}
	})

	// Fixed time avoids intermittent failures at
	// thirty-second boundaries.
	now := time.Unix(1800000015, 0).UTC()

	cases := []struct {
		name   string
		offset time.Duration
	}{
		{
			name:   "current_step",
			offset: 0,
		},
		{
			name:   "previous_step",
			offset: -30 * time.Second,
		},
		{
			name:   "next_step",
			offset: 30 * time.Second,
		},
	}

	for _, tc := range cases {

		t.Run(tc.name, func(t *testing.T) {

			codeTime := now.Add(tc.offset)

			code, err := totp.GenerateCode(
				enrollment.Secret,
				codeTime,
			)

			if err != nil {
				t.Fatal(err)
			}

			step, valid, err := manager.Validate(
				enrollment.Secret,
				code,
				now,
			)

			if err != nil {
				t.Fatal(err)
			}

			if !valid {
				t.Fatal("valid code rejected")
			}

			expectedStep := codeTime.Unix() / 30

			if step != expectedStep {
				t.Fatalf(
					"expected step %d, got %d",
					expectedStep,
					step,
				)
			}
		})
	}

	t.Run("malformed_code", func(t *testing.T) {

		_, valid, err := manager.Validate(
			enrollment.Secret,
			"ABC123",
			now,
		)

		if err != nil {
			t.Fatal(err)
		}

		if valid {
			t.Fatal("malformed code accepted")
		}
	})

	t.Run("invalid_code", func(t *testing.T) {

		// Find a numeric code that does not match
		// any accepted time step.
		for _, code := range []string{
			"000000",
			"111111",
			"222222",
			"333333",
		} {

			_, valid, err := manager.Validate(
				enrollment.Secret,
				code,
				now,
			)

			if err != nil {
				t.Fatal(err)
			}

			if !valid {
				return
			}
		}

		t.Fatal("all candidate invalid codes accepted")
	})
}
