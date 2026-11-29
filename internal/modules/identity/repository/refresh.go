package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"diary-api/internal/modules/identity/domain"
)

func (r *SessionRepository) Rotate(
	ctx context.Context,
	attempt domain.RefreshAttempt,
) (domain.RefreshIdentity, error) {
	var userID int64
	var familyID int64
	empty := domain.RefreshIdentity{}

	// Discover the immutable identifiers before
	// acquiring transactional locks.
	err := r.db.QueryRowContext(
		ctx,
		`SELECT user_id, family_id
         FROM auth_sessions
         WHERE refresh_token_hash = ?`,
		attempt.CurrentTokenHash,
	).Scan(&userID, &familyID)

	if errors.Is(err, sql.ErrNoRows) {
		return empty, domain.ErrInvalidRefreshToken
	}

	if err != nil {
		return empty, fmt.Errorf(
			"find refresh session: %w", err,
		)
	}

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return empty, fmt.Errorf(
			"begin refresh transaction: %w", err,
		)
	}

	defer tx.Rollback()

	// 1. Lock the user.
	var locked bool
	var lockedUntil sql.NullTime
	var deletedAt sql.NullTime

	err = tx.QueryRowContext(
		ctx,
		`SELECT locked, locked_until, deleted_at
         FROM users
         WHERE id = ?
         FOR UPDATE`,
		userID,
	).Scan(
		&locked,
		&lockedUntil,
		&deletedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return empty, domain.ErrInvalidRefreshToken
	}

	if err != nil {
		return empty, fmt.Errorf(
			"lock refresh account: %w", err,
		)
	}

	// 2. Lock the session family.
	var familyExpiresAt time.Time
	var familyRevokedAt sql.NullTime

	err = tx.QueryRowContext(
		ctx,
		`SELECT expires_at, revoked_at
         FROM auth_session_families
         WHERE id = ? AND user_id = ?
         FOR UPDATE`,
		familyID,
		userID,
	).Scan(
		&familyExpiresAt,
		&familyRevokedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return empty, domain.ErrInvalidRefreshToken
	}

	if err != nil {
		return empty, fmt.Errorf(
			"lock session family: %w", err,
		)
	}

	// 3. Lock and reread the submitted token.
	var sessionID int64
	var expiresAt time.Time
	var consumedAt sql.NullTime
	var revokedAt sql.NullTime
	var userAgent sql.NullString
	var ipAddress sql.NullString

	err = tx.QueryRowContext(
		ctx,
		`SELECT
             id,
             expires_at,
             consumed_at,
             revoked_at,
             user_agent,
             ip_address
         FROM auth_sessions
         WHERE refresh_token_hash = ?
           AND family_id = ?
           AND user_id = ?
         FOR UPDATE`,
		attempt.CurrentTokenHash,
		familyID,
		userID,
	).Scan(
		&sessionID,
		&expiresAt,
		&consumedAt,
		&revokedAt,
		&userAgent,
		&ipAddress,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return empty, domain.ErrInvalidRefreshToken
	}

	if err != nil {
		return empty, fmt.Errorf(
			"lock refresh token: %w", err,
		)
	}

	now := time.Now().UTC()

	if familyRevokedAt.Valid ||
		!now.Before(familyExpiresAt) {
		return empty, domain.ErrInvalidRefreshToken
	}

	// 4. Detect reuse of a consumed token.
	if consumedAt.Valid {
		_, err := tx.ExecContext(
			ctx,
			`UPDATE auth_session_families
             SET revoked_at = ?
             WHERE id = ?
               AND revoked_at IS NULL`,
			now,
			familyID,
		)

		if err != nil {
			return empty, fmt.Errorf(
				"revoke compromised family: %w", err,
			)
		}

		if err := tx.Commit(); err != nil {
			return empty, fmt.Errorf(
				"commit replay revocation: %w", err,
			)
		}

		return empty, domain.ErrRefreshTokenReplay
	}

	// 5. Enforce account and token status.
	if locked || deletedAt.Valid {
		return empty, domain.ErrInvalidRefreshToken
	}

	if lockedUntil.Valid &&
		now.Before(lockedUntil.Time) {
		return empty, domain.ErrInvalidRefreshToken
	}

	if revokedAt.Valid || !now.Before(expiresAt) {
		return empty, domain.ErrInvalidRefreshToken
	}

	// 6. Consume the current token.
	_, err = tx.ExecContext(
		ctx,
		`UPDATE auth_sessions
         SET consumed_at = ?
         WHERE id = ?`,
		now,
		sessionID,
	)

	if err != nil {
		return empty, fmt.Errorf(
			"consume refresh token: %w", err,
		)
	}

	// 7. Insert the replacement token.
	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO auth_sessions (
             family_id,
             user_id,
             refresh_token_hash,
             user_agent,
             ip_address,
             expires_at
         )
         VALUES (?, ?, ?, ?, ?, ?)`,
		familyID,
		userID,
		attempt.NewTokenHash,
		userAgent,
		ipAddress,
		familyExpiresAt,
	)

	if err != nil {
		return empty, fmt.Errorf(
			"insert rotated token: %w", err,
		)
	}

	// 8. Commit both changes atomically.
	if err := tx.Commit(); err != nil {
		return empty, fmt.Errorf(
			"commit refresh rotation: %w", err,
		)
	}

	return domain.RefreshIdentity{
		UserID:   userID,
		FamilyID: familyID,
	}, nil
}
