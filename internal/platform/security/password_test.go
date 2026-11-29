package security

import (
	"errors"
	"testing"
)

func TestPasswordHasher(t *testing.T) {
	hasher := NewPasswordHasher()
	password := "MySecurePassword123!"

	hash, err := hasher.Hash(password)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	if hash == password {
		t.Fatal("hash must not equal plaintext password")
	}

	t.Run("correct password", func(t *testing.T) {
		valid, err := hasher.Verify(password, hash)

		if err != nil {
			t.Fatalf("verify password: %v", err)
		}

		if !valid {
			t.Error("correct password was rejected")
		}
	})

	t.Run("incorrect password", func(t *testing.T) {
		valid, err := hasher.Verify("WrongPassword", hash)

		if err != nil {
			t.Fatalf("verify password: %v", err)
		}

		if valid {
			t.Error("incorrect password was accepted")
		}
	})

	t.Run("unique salts", func(t *testing.T) {
		secondHash, err := hasher.Hash(password)

		if err != nil {
			t.Fatalf("hash password: %v", err)
		}

		if hash == secondHash {
			t.Error("identical passwords produced identical hashes")
		}
	})
}

func TestInvalidPasswordHashes(t *testing.T) {
	hasher := NewPasswordHasher()

	tests := []string{
		"",
		"invalid-hash",
		"$bcrypt$v=19$m=65536,t=3,p=2$salt$hash",
		"$argon2id$v=99$m=65536,t=3,p=2$salt$hash",
		"$argon2id$v=19$m=999999999,t=3,p=2$salt$hash",
		"$argon2id$v=19$m=65536,t=0,p=2$salt$hash",
		"$argon2id$v=19$m=65536,t=3,p=0$salt$hash",
		"$argon2id$v=19$m=65536,t=3,p=2$invalid$invalid",
	}

	for _, hash := range tests {
		t.Run(hash, func(t *testing.T) {
			valid, err := hasher.Verify("password", hash)

			if valid {
				t.Error("invalid hash was accepted")
			}

			if !errors.Is(err, ErrInvalidHash) {
				t.Errorf(
					"expected ErrInvalidHash, got %v",
					err,
				)
			}
		})
	}
}

func BenchmarkPasswordHash(b *testing.B) {
	hasher := NewPasswordHasher()

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		if _, err := hasher.Hash(
			"MySecurePassword123!",
		); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPasswordVerify(b *testing.B) {
	hasher := NewPasswordHasher()
	password := "MySecurePassword123!"

	hash, err := hasher.Hash(password)
	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		valid, err := hasher.Verify(password, hash)

		if err != nil || !valid {
			b.Fatalf("verification failed: %v", err)
		}
	}
}
