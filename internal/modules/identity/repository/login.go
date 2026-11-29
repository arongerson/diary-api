package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/modules/identity/repository/identitydb"
)

const (
	maxFailedAttempts = 5
	lockoutDuration   = 15 * time.Minute
)

func (r *UserRepository) ApplyLoginAttempt(
	ctx context.Context,
	attempt domain.LoginAttempt,
) (*domain.User, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin login transaction: %w", err)
	}

	defer tx.Rollback()

	queries := r.queries.WithTx(tx)

	row, err := queries.GetUserForUpdate(
		ctx,
		attempt.UserID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrUserNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("lock user row: %w", err)
	}

	user := toDomainUser(row)
	now := time.Now().UTC()

	// Ensure the password has not changed since verification.
	if user.PasswordHash != attempt.ExpectedPasswordHash {
		return nil, domain.ErrAccountChanged
	}

	// Administrative account lock.
	if user.Locked {
		return nil, domain.ErrAccountLocked
	}

	// Active temporary account lock.
	if user.LockedUntil != nil &&
		now.Before(*user.LockedUntil) {
		return nil, domain.ErrAccountLocked
	}

	// Do not issue tokens before completing 2FA.
	if attempt.PasswordValid && user.TwoFactorEnabled {
		return nil, domain.ErrTwoFactorRequired
	}

	if !attempt.PasswordValid {
		failures := user.FailedLoginAttempts

		// An expired lockout starts a new failure window.
		if user.LockedUntil != nil {
			failures = 0
		}

		failures++

		var lockedUntil sql.NullTime

		if failures >= maxFailedAttempts {
			lockedUntil = sql.NullTime{
				Time:  now.Add(lockoutDuration),
				Valid: true,
			}
		}

		err := queries.UpdateFailedLoginState(
			ctx,
			identitydb.UpdateFailedLoginStateParams{
				FailedLoginAttempts: int32(failures),
				LockedUntil:         lockedUntil,
				ID:                  user.ID,
			},
		)

		if err != nil {
			return nil, fmt.Errorf(
				"update failed login state: %w", err,
			)
		}

		// Failed login state must be persisted.
		if err := tx.Commit(); err != nil {
			return nil, fmt.Errorf(
				"commit failed login: %w", err,
			)
		}

		return nil, domain.ErrInvalidCredentials
	}

	if err := queries.CompleteSuccessfulLogin(
		ctx,
		user.ID,
	); err != nil {
		return nil, fmt.Errorf(
			"complete successful login: %w", err,
		)
	}

	updated, err := queries.GetUserByID(ctx, user.ID)
	if err != nil {
		return nil, fmt.Errorf(
			"retrieve updated user: %w", err,
		)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf(
			"commit successful login: %w", err,
		)
	}

	return toDomainUser(updated), nil
}
