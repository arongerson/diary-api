package repository

import (
	"context"
	"crypto/hmac"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/modules/identity/repository/identitydb"
)

func (r *UserRepository) FindByEmail(
	ctx context.Context,
	email string,
) (*domain.User, error) {

	row, err := r.queries.GetUserByEmail(
		ctx,
		email,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrUserNotFound
	}

	if err != nil {
		return nil, err
	}

	return toDomainUser(row), nil
}

func (r *UserRepository) ChangePassword(
	ctx context.Context,
	userID int64,
	expectedPasswordHash string,
	newPasswordHash string,
) error {

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return err
	}

	defer tx.Rollback()

	queries := r.queries.WithTx(tx)

	user, err := lockAccountForChange(
		ctx,
		queries,
		userID,
		expectedPasswordHash,
	)

	if err != nil {
		return err
	}

	if err := revalidateMutationSession(ctx, tx, user.ID); err != nil {
		return err
	}

	if err := verifySensitiveOperation(
		ctx,
		tx,
		user,
		r.sensitiveGuard,
	); err != nil {

		return err
	}

	if err := applyPasswordChange(
		ctx,
		tx,
		userID,
		newPasswordHash,
	); err != nil {

		return err
	}

	return tx.Commit()
}

func applyPasswordChange(
	ctx context.Context,
	tx *sql.Tx,
	userID int64,
	newPasswordHash string,
) error {

	queries := identitydb.New(tx)

	err := queries.UpdateUserPassword(
		ctx,
		identitydb.UpdateUserPasswordParams{
			PasswordHash: newPasswordHash,
			ID:           userID,
		},
	)

	if err != nil {
		return err
	}

	// Clear temporary account locking.
	_, err = tx.ExecContext(
		ctx,
		`UPDATE users
		 SET failed_login_attempts = 0,
		     locked_until = NULL,
		     updated_at = CURRENT_TIMESTAMP(6)
		 WHERE id = ?
		   AND deleted_at IS NULL`,
		userID,
	)

	if err != nil {
		return err
	}

	if err := consumePasswordResetCodes(
		ctx,
		tx,
		userID,
	); err != nil {

		return err
	}

	_, err = queries.RevokeAllSessionFamilies(
		ctx,
		userID,
	)

	if err != nil {
		return err
	}

	if _, err := tx.ExecContext(
		ctx,
		`
	UPDATE login_challenges
	SET consumed_at = CURRENT_TIMESTAMP(6)
	WHERE user_id = ?
	  AND consumed_at IS NULL
	`,
		userID,
	); err != nil {

		return err
	}

	return queries.RevokeAllUserSessions(
		ctx,
		userID,
	)
}

func consumePasswordResetCodes(
	ctx context.Context,
	tx *sql.Tx,
	userID int64,
) error {

	_, err := tx.ExecContext(
		ctx,
		`UPDATE verification_codes
		 SET consumed_at = CURRENT_TIMESTAMP(6)
		 WHERE user_id = ?
		   AND purpose = 'PASSWORD_RESET'
		   AND consumed_at IS NULL`,
		userID,
	)

	return err
}

func lockPasswordResetAccount(
	ctx context.Context,
	tx *sql.Tx,
	userID int64,
	expectedEmail string,
	expectedPasswordHash string,
) (*domain.User, error) {

	queries := identitydb.New(tx)

	row, err := queries.GetUserForUpdate(
		ctx,
		userID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrResetNotEligible
	}

	if err != nil {
		return nil, err
	}

	user := toDomainUser(row)

	// Temporary locks do not prevent password reset.
	if user.Locked || !user.EmailVerified {
		return nil, domain.ErrResetNotEligible
	}

	if user.Email != expectedEmail ||
		user.PasswordHash != expectedPasswordHash {

		return nil, domain.ErrAccountChanged
	}

	return user, nil
}

func (r *UserRepository) IssuePasswordResetCode(
	ctx context.Context,
	code domain.PasswordResetCode,
) error {

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return err
	}

	defer tx.Rollback()

	_, err = lockPasswordResetAccount(
		ctx,
		tx,
		code.UserID,
		code.ExpectedEmail,
		code.ExpectedPasswordHash,
	)

	if err != nil {
		return err
	}

	var latest sql.NullTime

	err = tx.QueryRowContext(
		ctx,
		`SELECT MAX(created_at)
		 FROM verification_codes
		 WHERE user_id = ?
		   AND purpose = 'PASSWORD_RESET'`,
		code.UserID,
	).Scan(&latest)

	if err != nil {
		return err
	}

	now := time.Now().UTC()

	if latest.Valid &&
		now.Sub(latest.Time) < domain.ResetResendDelay {

		return domain.ErrResetRateLimited
	}

	var count int

	err = tx.QueryRowContext(
		ctx,
		`SELECT COUNT(*)
		 FROM verification_codes
		 WHERE user_id = ?
		   AND purpose = 'PASSWORD_RESET'
		   AND created_at >= ?`,
		code.UserID,
		now.Add(-time.Hour),
	).Scan(&count)

	if err != nil {
		return err
	}

	if count >= domain.ResetHourlyLimit {
		return domain.ErrResetRateLimited
	}

	if err := consumePasswordResetCodes(
		ctx,
		tx,
		code.UserID,
	); err != nil {

		return err
	}

	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO verification_codes (
		     user_id,
		     purpose,
		     code_hash,
		     attempts,
		     max_attempts,
		     expires_at
		 ) VALUES (?, 'PASSWORD_RESET', ?, 0, ?, ?)`,
		code.UserID,
		code.CodeHash,
		domain.ResetMaxAttempts,
		code.ExpiresAt,
	)

	if err != nil {
		return err
	}

	return tx.Commit()
}

func (r *UserRepository) ResetPassword(
	ctx context.Context,
	userID int64,
	expectedEmail string,
	expectedPasswordHash string,
	submittedCodeHash []byte,
	newPasswordHash string,
) error {

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return err
	}

	defer tx.Rollback()

	_, err = lockPasswordResetAccount(
		ctx,
		tx,
		userID,
		expectedEmail,
		expectedPasswordHash,
	)

	if err != nil {
		return err
	}

	var (
		codeID      int64
		codeHash    []byte
		attempts    int
		maxAttempts int
		expiresAt   time.Time
	)

	err = tx.QueryRowContext(
		ctx,
		`SELECT
		     id,
		     code_hash,
		     attempts,
		     max_attempts,
		     expires_at
		 FROM verification_codes
		 WHERE user_id = ?
		   AND purpose = 'PASSWORD_RESET'
		   AND consumed_at IS NULL
		 ORDER BY id DESC
		 LIMIT 1
		 FOR UPDATE`,
		userID,
	).Scan(
		&codeID,
		&codeHash,
		&attempts,
		&maxAttempts,
		&expiresAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrInvalidResetCode
	}

	if err != nil {
		return err
	}

	if !time.Now().UTC().Before(expiresAt) ||
		attempts >= maxAttempts {

		return domain.ErrInvalidResetCode
	}

	if !hmac.Equal(codeHash, submittedCodeHash) {

		_, err := tx.ExecContext(
			ctx,
			`UPDATE verification_codes
			 SET attempts = attempts + 1
			 WHERE id = ?`,
			codeID,
		)

		if err != nil {
			return err
		}

		// Important: commit the failed attempt.
		if err := tx.Commit(); err != nil {
			return fmt.Errorf(
				"commit failed reset attempt: %w",
				err,
			)
		}

		return domain.ErrInvalidResetCode
	}

	if err := applyPasswordChange(
		ctx,
		tx,
		userID,
		newPasswordHash,
	); err != nil {

		return err
	}

	return tx.Commit()
}
