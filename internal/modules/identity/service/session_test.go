package service

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"diary-api/internal/modules/identity/domain"
)

type mockSessionWriter struct {
	createFunc func(
		context.Context,
		*domain.Session,
	) error
}

func (m *mockSessionWriter) Create(
	ctx context.Context,
	session *domain.Session,
) error {
	return m.createFunc(ctx, session)
}

type mockRefreshTokenGenerator struct {
	generateFunc func() (string, []byte, error)
}

func (m *mockRefreshTokenGenerator) Generate() (
	string,
	[]byte,
	error,
) {
	return m.generateFunc()
}

func TestCreateSession(t *testing.T) {
	internalErr := errors.New("internal failure")

	tests := []struct {
		name         string
		userID       int64
		tokenErr     error
		repoErr      error
		wantErr      error
		wantGenerate bool
		wantCreate   bool
	}{
		{
			name:         "successful_session",
			userID:       42,
			wantGenerate: true,
			wantCreate:   true,
		},
		{
			name:    "invalid_user_ID",
			wantErr: domain.ErrInvalidCredentials,
		},
		{
			name:         "token_generation_failure",
			userID:       42,
			tokenErr:     internalErr,
			wantErr:      internalErr,
			wantGenerate: true,
		},
		{
			name:         "database_failure",
			userID:       42,
			repoErr:      internalErr,
			wantErr:      internalErr,
			wantGenerate: true,
			wantCreate:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			generated := false
			created := false

			expectedHash := bytes.Repeat(
				[]byte{0x42},
				32,
			)

			ttl := 30 * 24 * time.Hour
			before := time.Now().UTC()

			tokens := &mockRefreshTokenGenerator{
				generateFunc: func() (
					string,
					[]byte,
					error,
				) {
					generated = true

					if tt.tokenErr != nil {
						return "", nil, tt.tokenErr
					}

					return "raw-token", expectedHash, nil
				},
			}

			repo := &mockSessionWriter{
				createFunc: func(
					ctx context.Context,
					session *domain.Session,
				) error {
					created = true

					if session.UserID != tt.userID {
						t.Error("incorrect session user")
					}

					if session.ExpectedPasswordHash != "verified-password-hash" {
						t.Error("incorrect expected password hash")
					}

					if !bytes.Equal(
						session.RefreshTokenHash,
						expectedHash,
					) {
						t.Error("incorrect token hash")
					}

					if session.ExpiresAt.Before(before.Add(ttl)) {
						t.Error("incorrect expiration")
					}

					if session.ExpiresAt.After(
						time.Now().UTC().Add(ttl),
					) {
						t.Error("expiration exceeds TTL")
					}

					if tt.repoErr != nil {
						return tt.repoErr
					}

					session.ID = 100

					return nil
				},
			}

			svc, err := NewSessionService(
				repo,
				tokens,
				ttl,
			)

			if err != nil {
				t.Fatal(err)
			}

			result, err := svc.CreateSession(
				t.Context(),
				SessionInput{
					UserID:               tt.userID,
					ExpectedPasswordHash: "verified-password-hash",
				},
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if generated != tt.wantGenerate {
				t.Error("unexpected token generation")
			}

			if created != tt.wantCreate {
				t.Error("unexpected session persistence")
			}

			if tt.wantErr != nil {
				if result != nil {
					t.Fatal("expected nil result")
				}

				return
			}

			if result == nil {
				t.Fatal("missing session result")
			}

			if result.SessionID != 100 {
				t.Error("incorrect session ID")
			}

			if result.RefreshToken != "raw-token" {
				t.Error("incorrect refresh token")
			}
		})
	}
}
