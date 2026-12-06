package service

import (
	"context"
	"errors"
	"testing"

	"diary-api/internal/modules/identity/domain"
)

type mockLoginRepository struct {
	findFunc func(
		context.Context,
		string,
	) (*domain.User, error)

	applyFunc func(
		context.Context,
		domain.LoginAttempt,
	) (*domain.User, error)
}

func (m *mockLoginRepository) FindForLogin(
	ctx context.Context,
	identifier string,
) (*domain.User, error) {
	return m.findFunc(ctx, identifier)
}

func (m *mockLoginRepository) ApplyLoginAttempt(
	ctx context.Context,
	attempt domain.LoginAttempt,
) (*domain.User, error) {
	return m.applyFunc(ctx, attempt)
}

type mockLoginHasher struct {
	hashFunc   func(string) (string, error)
	verifyFunc func(string, string) (bool, error)
}

func (m *mockLoginHasher) Hash(
	password string,
) (string, error) {
	return m.hashFunc(password)
}

func (m *mockLoginHasher) Verify(
	password string,
	hash string,
) (bool, error) {
	return m.verifyFunc(password, hash)
}

type mockAccessTokenIssuer struct {
	generateFunc func(
		int64,
		int64,
	) (string, error)
}

type mockSessionCreator struct {
	createFunc func(
		context.Context,
		SessionInput,
	) (*SessionResult, error)
}

func (m *mockSessionCreator) CreateSession(
	ctx context.Context,
	input SessionInput,
) (*SessionResult, error) {
	return m.createFunc(ctx, input)
}

func (m *mockAccessTokenIssuer) GenerateAccessToken(
	userID int64,
	sessionID int64,
) (string, error) {
	return m.generateFunc(userID, sessionID)
}

func (m *mockAccessTokenIssuer) ExpiresIn() int64 {
	return 900
}

func TestLogin(t *testing.T) {
	internalError := errors.New("internal failure")

	tests := []struct {
		name          string
		findErr       error
		passwordValid bool
		verifyErr     error
		applyErr      error
		tokenErr      error
		wantErr       error
		wantApply     bool
		wantToken     bool
		wantDummyHash bool
		sessionErr    error
		wantSession   bool
	}{
		{
			name:          "successful_login",
			passwordValid: true,
			wantApply:     true,
			wantToken:     true,
			wantSession:   true,
		},
		{
			name:      "incorrect_password",
			applyErr:  domain.ErrInvalidCredentials,
			wantErr:   domain.ErrInvalidCredentials,
			wantApply: true,
		},
		{
			name:          "nonexistent_account",
			findErr:       domain.ErrUserNotFound,
			wantErr:       domain.ErrInvalidCredentials,
			wantDummyHash: true,
		},
		{
			name:          "locked_account",
			passwordValid: true,
			applyErr:      domain.ErrAccountLocked,
			wantErr:       domain.ErrInvalidCredentials,
			wantApply:     true,
		},
		{
			name:          "account_changed",
			passwordValid: true,
			applyErr:      domain.ErrAccountChanged,
			wantErr:       domain.ErrInvalidCredentials,
			wantApply:     true,
		},
		{
			name:          "account_deleted_during_login",
			passwordValid: true,
			applyErr:      domain.ErrUserNotFound,
			wantErr:       domain.ErrInvalidCredentials,
			wantApply:     true,
		},
		{
			name:          "two_factor_required",
			passwordValid: true,
			applyErr:      domain.ErrTwoFactorRequired,
			wantErr:       domain.ErrTwoFactorRequired,
			wantApply:     true,
		},
		{
			name:    "database_lookup_failure",
			findErr: internalError,
			wantErr: internalError,
		},
		{
			name:      "password_verification_failure",
			verifyErr: internalError,
			wantErr:   internalError,
		},
		{
			name:          "transaction_failure",
			passwordValid: true,
			applyErr:      internalError,
			wantErr:       internalError,
			wantApply:     true,
		},
		{
			name:          "token_generation_failure",
			passwordValid: true,
			tokenErr:      internalError,
			wantErr:       internalError,
			wantApply:     true,
			wantToken:     true,
			wantSession:   true,
		},
		{
			name:          "session_creation_failure",
			passwordValid: true,
			sessionErr:    internalError,
			wantErr:       internalError,
			wantApply:     true,
			wantToken:     false,
			wantSession:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			user := &domain.User{
				ID:           42,
				Username:     "testuser",
				Email:        "testuser@example.com",
				PasswordHash: "stored-password-hash",
			}

			applyCalled := false
			tokenCalled := false
			dummyHashUsed := false

			repo := &mockLoginRepository{
				findFunc: func(
					ctx context.Context,
					identifier string,
				) (*domain.User, error) {
					if identifier != "testuser" {
						t.Errorf(
							"unexpected identifier: %q",
							identifier,
						)
					}

					if tt.findErr != nil {
						return nil, tt.findErr
					}

					return user, nil
				},

				applyFunc: func(
					ctx context.Context,
					attempt domain.LoginAttempt,
				) (*domain.User, error) {
					applyCalled = true

					if attempt.UserID != user.ID {
						t.Error("incorrect user ID")
					}

					if attempt.ExpectedPasswordHash != user.PasswordHash {
						t.Error("incorrect expected password hash")
					}

					if attempt.PasswordValid != tt.passwordValid {
						t.Error("incorrect password verification result")
					}

					if tt.applyErr != nil {
						return nil, tt.applyErr
					}

					return user, nil
				},
			}

			hasher := &mockLoginHasher{
				hashFunc: func(password string) (string, error) {
					return "dummy-hash", nil
				},

				verifyFunc: func(
					password string,
					hash string,
				) (bool, error) {
					if password != "test-password" {
						t.Error("unexpected password")
					}

					if hash == "dummy-hash" {
						dummyHashUsed = true
					} else if hash != user.PasswordHash {
						t.Error("unexpected password hash")
					}

					return tt.passwordValid, tt.verifyErr
				},
			}

			tokens := &mockAccessTokenIssuer{
				generateFunc: func(userID int64, sessionID int64) (string, error) {
					tokenCalled = true

					if userID != user.ID {
						t.Error("incorrect token subject")
					}

					if sessionID != 7 {
						t.Error("incorrect session family ID")
					}

					if tt.tokenErr != nil {
						return "", tt.tokenErr
					}

					return "test-access-token", nil
				},
			}

			sessionCalled := false

			sessions := &mockSessionCreator{
				createFunc: func(
					ctx context.Context,
					input SessionInput,
				) (*SessionResult, error) {
					sessionCalled = true

					if input.UserID != user.ID {
						t.Error("incorrect session user ID")
					}

					if input.ExpectedPasswordHash != user.PasswordHash {
						t.Error("incorrect expected password hash")
					}

					if tt.sessionErr != nil {
						return nil, tt.sessionErr
					}

					return &SessionResult{
						SessionID:    1,
						FamilyID:     7,
						RefreshToken: "test-refresh-token",
					}, nil
				},
			}

			svc, err := NewLoginService(
				repo,
				hasher,
				tokens,
				sessions,
			)
			if err != nil {
				t.Fatal(err)
			}

			result, err := svc.Login(
				context.Background(),
				LoginInput{
					Identifier: " testuser ",
					Password:   "test-password",
				},
			)

			if sessionCalled != tt.wantSession {
				t.Error("unexpected session creation call")
			}

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected error %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if applyCalled != tt.wantApply {
				t.Errorf("unexpected repository apply call")
			}

			if tokenCalled != tt.wantToken {
				t.Errorf("unexpected token generation call")
			}

			if dummyHashUsed != tt.wantDummyHash {
				t.Errorf("unexpected dummy hash usage")
			}

			if tt.wantErr != nil {
				if result != nil {
					t.Fatal("expected nil login result")
				}

				return
			}

			if result == nil {
				t.Fatal("expected login result")
			}

			if result.AccessToken != "test-access-token" {
				t.Error("incorrect access token")
			}

			if result.RefreshToken != "test-refresh-token" {
				t.Error("incorrect refresh token")
			}

			if result.ExpiresIn != 900 {
				t.Error("incorrect expiration duration")
			}

			if result.User == nil || result.User.ID != user.ID {
				t.Error("incorrect authenticated user")
			}
		})
	}
}

func TestNewLoginServiceHashFailure(t *testing.T) {
	expectedErr := errors.New("hash generation failed")

	hasher := &mockLoginHasher{
		hashFunc: func(password string) (string, error) {
			return "", expectedErr
		},
	}

	svc, err := NewLoginService(
		nil,
		hasher,
		nil,
		nil,
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}

	if svc != nil {
		t.Fatal("expected nil service")
	}
}
