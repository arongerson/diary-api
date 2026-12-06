package service

import (
	"context"
	"errors"
	"testing"

	"diary-api/internal/modules/identity/domain"
)

type accountRepositoryStub struct {
	user         *domain.User
	changes      domain.ProfileChanges
	updateCalled bool
	deleteCalled bool
	updateErr    error
}

func (r *accountRepositoryStub) FindByID(
	_ context.Context,
	_ int64,
) (*domain.User, error) {

	return r.user, nil
}

func (r *accountRepositoryStub) UpdateProfile(
	_ context.Context,
	_ int64,
	_ string,
	_ string,
	changes domain.ProfileChanges,
) (*domain.User, error) {

	r.updateCalled = true
	r.changes = changes

	if r.updateErr != nil {
		return nil, r.updateErr
	}

	return r.user, nil
}

func (r *accountRepositoryStub) DeleteAccount(
	_ context.Context,
	_ int64,
	_ string,
) error {

	r.deleteCalled = true

	return nil
}

type accountVerifierStub struct {
	valid  bool
	called bool
}

func (v *accountVerifierStub) Verify(
	_ string,
	_ string,
) (bool, error) {

	v.called = true

	return v.valid, nil
}

func TestAccountUpdateProfile(t *testing.T) {

	email := "NewEmail@example.com"
	phone := "+17651234567"
	invalidPhone := "123"
	invalidEmail := "not-an-email"

	tests := []struct {
		name          string
		changes       domain.ProfileChanges
		password      string
		passwordValid bool
		wantErr       error
		wantUpdate    bool
		wantVerify    bool
	}{
		{
			name: "change_phone_number",
			changes: domain.ProfileChanges{
				PhoneNumberPresent: true,
				PhoneNumber:        &phone,
			},
			wantUpdate: true,
		},
		{
			name: "remove_phone_number",
			changes: domain.ProfileChanges{
				PhoneNumberPresent: true,
			},
			wantUpdate: true,
		},
		{
			name: "change_email_with_password",
			changes: domain.ProfileChanges{
				Email: &email,
			},
			password:      "currentPassword",
			passwordValid: true,
			wantUpdate:    true,
			wantVerify:    true,
		},
		{
			name: "email_change_without_password",
			changes: domain.ProfileChanges{
				Email: &email,
			},
			wantErr: domain.ErrCurrentPasswordRequired,
		},
		{
			name: "email_change_with_wrong_password",
			changes: domain.ProfileChanges{
				Email: &email,
			},
			password:   "wrongPassword",
			wantErr:    domain.ErrIncorrectCurrentPassword,
			wantVerify: true,
		},
		{
			name: "invalid_email",
			changes: domain.ProfileChanges{
				Email: &invalidEmail,
			},
			wantErr: domain.ErrInvalidProfileUpdate,
		},
		{
			name: "invalid_phone",
			changes: domain.ProfileChanges{
				PhoneNumberPresent: true,
				PhoneNumber:        &invalidPhone,
			},
			wantErr: domain.ErrInvalidProfileUpdate,
		},
		{
			name:    "empty_update",
			wantErr: domain.ErrInvalidProfileUpdate,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			repo := &accountRepositoryStub{
				user: &domain.User{
					ID:           1,
					Username:     "testuser",
					Email:        "old@example.com",
					PasswordHash: "testhash",
				},
			}

			verifier := &accountVerifierStub{
				valid: tt.passwordValid,
			}

			accountService := NewAccountService(
				repo,
				verifier,
			)

			_, err := accountService.UpdateProfile(
				t.Context(),
				1,
				UpdateProfileInput{
					Changes:         tt.changes,
					CurrentPassword: tt.password,
				},
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if repo.updateCalled != tt.wantUpdate {
				t.Fatal("unexpected repository update")
			}

			if verifier.called != tt.wantVerify {
				t.Fatal("unexpected password verification")
			}

			if tt.wantUpdate && tt.changes.Email != nil {

				if repo.changes.Email == nil ||
					*repo.changes.Email != "newemail@example.com" {

					t.Fatal("email was not normalized")
				}
			}

			if tt.wantUpdate &&
				tt.changes.PhoneNumberPresent {

				if !repo.changes.PhoneNumberPresent {
					t.Fatal("phone update was lost")
				}

				if tt.changes.PhoneNumber == nil &&
					repo.changes.PhoneNumber != nil {

					t.Fatal("phone removal was lost")
				}
			}
		})
	}
}

func TestAccountDelete(t *testing.T) {

	tests := []struct {
		name          string
		password      string
		passwordValid bool
		wantErr       error
		wantDelete    bool
	}{
		{
			name:          "successful_deletion",
			password:      "currentPassword",
			passwordValid: true,
			wantDelete:    true,
		},
		{
			name:    "missing_password",
			wantErr: domain.ErrCurrentPasswordRequired,
		},
		{
			name:     "incorrect_password",
			password: "wrongPassword",
			wantErr:  domain.ErrIncorrectCurrentPassword,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			repo := &accountRepositoryStub{
				user: &domain.User{
					ID:           1,
					PasswordHash: "testhash",
				},
			}

			verifier := &accountVerifierStub{
				valid: tt.passwordValid,
			}

			accountService := NewAccountService(
				repo,
				verifier,
			)

			err := accountService.DeleteAccount(
				t.Context(),
				1,
				tt.password,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if repo.deleteCalled != tt.wantDelete {
				t.Fatal("unexpected account deletion")
			}
		})
	}
}
