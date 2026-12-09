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

func consumeEmailVerificationCodes(
	ctx context.Context,
	tx *sql.Tx,
	userID int64,
) error {

	_, err := tx.ExecContext(
		ctx,
		`UPDATE verification_codes
		 SET consumed_at = CURRENT_TIMESTAMP(6)
		 WHERE user_id = ?
		   AND purpose = 'EMAIL_VERIFICATION'
		   AND consumed_at IS NULL`,
		userID,
	)

	return err
}

func (r *UserRepository) IssueEmailVerificationCode(
	ctx context.Context,
	code domain.EmailVerificationCode,
) error {

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return err
	}

	defer tx.Rollback()

	queries := identitydb.New(tx)

	user, err := lockAccountForChange(
		ctx,
		queries,
		code.UserID,
		code.ExpectedPasswordHash,
	)

	if err != nil {
		return err
	}

	if err := revalidateMutationSession(ctx, tx, user.ID); err != nil {
		return err
	}

	if user.Email != code.ExpectedEmail {
		return domain.ErrAccountChanged
	}

	if user.EmailVerified {
		return domain.ErrEmailAlreadyVerified
	}

	var latest sql.NullTime

	err = tx.QueryRowContext(
		ctx,
		`SELECT MAX(created_at)
		 FROM verification_codes
		 WHERE user_id = ?
		   AND purpose = 'EMAIL_VERIFICATION'`,
		code.UserID,
	).Scan(&latest)

	if err != nil {
		return err
	}

	now := time.Now().UTC()

	if latest.Valid &&
		now.Sub(latest.Time) <
			domain.EmailVerificationResendDelay {

		return domain.ErrEmailVerificationRateLimited
	}

	var count int

	err = tx.QueryRowContext(
		ctx,
		`SELECT COUNT(*)
		 FROM verification_codes
		 WHERE user_id = ?
		   AND purpose = 'EMAIL_VERIFICATION'
		   AND created_at >= ?`,
		code.UserID,
		now.Add(-time.Hour),
	).Scan(&count)

	if err != nil {
		return err
	}

	if count >= domain.EmailVerificationHourlyLimit {
		return domain.ErrEmailVerificationRateLimited
	}

	if err := consumeEmailVerificationCodes(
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
		 ) VALUES (
		     ?,
		     'EMAIL_VERIFICATION',
		     ?,
		     0,
		     ?,
		     ?
		 )`,
		code.UserID,
		code.CodeHash,
		domain.EmailVerificationMaxAttempts,
		code.ExpiresAt,
	)

	if err != nil {
		return err
	}

	return tx.Commit()
}

func (r *UserRepository) VerifyEmail(
	ctx context.Context,
	userID int64,
	expectedEmail string,
	expectedPasswordHash string,
	submittedCodeHash []byte,
) error {

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return err
	}

	defer tx.Rollback()

	queries := identitydb.New(tx)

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

	if user.Email != expectedEmail {
		return domain.ErrAccountChanged
	}

	if user.EmailVerified {
		return domain.ErrEmailAlreadyVerified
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
		   AND purpose = 'EMAIL_VERIFICATION'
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
		return domain.ErrInvalidEmailVerificationCode
	}

	if err != nil {
		return err
	}

	if !time.Now().UTC().Before(expiresAt) ||
		attempts >= maxAttempts {

		return domain.ErrInvalidEmailVerificationCode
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

		// Preserve the failed verification attempt.
		if err := tx.Commit(); err != nil {
			return fmt.Errorf(
				"commit email verification attempt: %w",
				err,
			)
		}

		return domain.ErrInvalidEmailVerificationCode
	}

	_, err = tx.ExecContext(
		ctx,
		`UPDATE users
		 SET email_verified = TRUE,
		     updated_at = CURRENT_TIMESTAMP(6)
		 WHERE id = ?
		   AND deleted_at IS NULL`,
		userID,
	)

	if err != nil {
		return err
	}

	if err := consumeEmailVerificationCodes(
		ctx,
		tx,
		userID,
	); err != nil {

		return err
	}

	return tx.Commit()
}
