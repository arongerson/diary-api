package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/modules/identity/repository/identitydb"
	"diary-api/internal/platform/security"
)

type TOTPRepository struct {
	db     *sql.DB
	cipher *security.SecretCipher
	totp   *security.TOTPManager
}

func NewTOTPRepository(
	db *sql.DB,
	cipher *security.SecretCipher,
	totp *security.TOTPManager,
) *TOTPRepository {

	return &TOTPRepository{
		db:     db,
		cipher: cipher,
		totp:   totp,
	}
}

func (r *TOTPRepository) SaveEnrollment(
	ctx context.Context,
	userID int64,
	expectedPasswordHash string,
	encryptedSecret []byte,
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

	if user.TwoFactorEnabled {
		return domain.ErrTOTPAlreadyEnabled
	}

	// Remove any previous pending enrollment.
	_, err = tx.ExecContext(
		ctx,
		`DELETE FROM user_two_factor
		 WHERE user_id = ?`,
		userID,
	)

	if err != nil {
		return err
	}

	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO user_two_factor (
		     user_id,
		     encrypted_secret,
		     created_at
		 )
		 VALUES (?, ?, CURRENT_TIMESTAMP(6))`,
		userID,
		encryptedSecret,
	)

	if err != nil {
		return err
	}

	return tx.Commit()
}

func (r *TOTPRepository) Enable(
	ctx context.Context,
	userID int64,
	expectedPasswordHash string,
	code string,
	recoveryCodes []security.RecoveryCode,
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

	if user.TwoFactorEnabled {
		return domain.ErrTOTPAlreadyEnabled
	}

	var encryptedSecret []byte
	var createdAt time.Time
	var confirmedAt sql.NullTime
	var lastUsedStep sql.NullInt64
	var enrollmentAttempts int

	err = tx.QueryRowContext(
		ctx,
		`SELECT encrypted_secret,
	        created_at,
	        confirmed_at,
	        last_used_step,
	        enrollment_attempts
	 FROM user_two_factor
	 WHERE user_id = ?
	 FOR UPDATE`,
		userID,
	).Scan(
		&encryptedSecret,
		&createdAt,
		&confirmedAt,
		&lastUsedStep,
		&enrollmentAttempts,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrTOTPSetupRequired
	}

	if err != nil {
		return err
	}

	if confirmedAt.Valid {
		return domain.ErrTOTPAlreadyEnabled
	}

	if enrollmentAttempts >= 5 {
		return domain.ErrTOTPRateLimited
	}

	now := time.Now().UTC()

	if !now.Before(
		createdAt.Add(domain.TOTPEnrollmentTTL),
	) {
		return domain.ErrTOTPSetupExpired
	}

	if err := checkSecondFactorLimit(ctx, tx, userID); err != nil {
		return err
	}
	secret, err := r.cipher.Decrypt(
		userID,
		encryptedSecret,
	)

	if err != nil {
		return err
	}

	step, valid, err := r.totp.Validate(
		secret,
		code,
		now,
	)

	if err != nil {
		return err
	}

	if !valid {

		_, err = tx.ExecContext(
			ctx,
			`UPDATE user_two_factor
		 SET enrollment_attempts =
		     enrollment_attempts + 1
		 WHERE user_id = ?`,
			userID,
		)

		if err != nil {
			return err
		}

		if err := recordSecondFactorFailure(ctx, tx, userID); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}

		return domain.ErrInvalidTOTPCode
	}

	if lastUsedStep.Valid &&
		step <= lastUsedStep.Int64 {

		return domain.ErrTOTPCodeReused
	}

	// Confirm the enrollment and consume the code.
	_, err = tx.ExecContext(
		ctx,
		`UPDATE user_two_factor
		 SET confirmed_at = CURRENT_TIMESTAMP(6),
		     last_used_step = ?
		 WHERE user_id = ?`,
		step,
		userID,
	)

	if err != nil {
		return err
	}

	// Enable two-factor authentication.
	_, err = tx.ExecContext(
		ctx,
		`UPDATE users
		 SET two_factor_enabled = TRUE,
		     updated_at = CURRENT_TIMESTAMP(6)
		 WHERE id = ?
		   AND deleted_at IS NULL`,
		userID,
	)

	if err != nil {
		return err
	}

	// Revoke existing access-token session families.
	_, err = queries.RevokeAllSessionFamilies(
		ctx,
		userID,
	)

	if err != nil {
		return err
	}

	// Revoke existing refresh tokens.
	err = queries.RevokeAllUserSessions(
		ctx,
		userID,
	)

	if err != nil {
		return err
	}

	// Generate the initial recovery code records.
	if err := replaceRecoveryCodes(
		ctx,
		queries,
		userID,
		recoveryCodes,
	); err != nil {

		return err
	}

	return tx.Commit()
}

func (r *TOTPRepository) Disable(
	ctx context.Context,
	userID int64,
	expectedPasswordHash string,
	factor domain.SecondFactor,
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

	if !user.TwoFactorEnabled {
		return domain.ErrTOTPNotEnabled
	}

	guard := NewSensitiveOperationGuard(
		r.cipher,
		r.totp,
	)

	if err := verifySensitiveFactor(
		ctx,
		tx,
		user,
		guard,
		factor,
	); err != nil {

		return err
	}

	_, err = tx.ExecContext(
		ctx,
		`
		UPDATE users
		SET
			two_factor_enabled = FALSE,
			updated_at = CURRENT_TIMESTAMP(6)
		WHERE id = ?
		  AND deleted_at IS NULL
		`,
		userID,
	)

	if err != nil {
		return err
	}

	_, err = tx.ExecContext(
		ctx,
		`
		DELETE FROM user_two_factor
		WHERE user_id = ?
		`,
		userID,
	)

	if err != nil {
		return err
	}

	_, err = tx.ExecContext(
		ctx,
		`
		DELETE FROM recovery_codes
		WHERE user_id = ?
		`,
		userID,
	)

	if err != nil {
		return err
	}

	_, err = tx.ExecContext(
		ctx,
		`
		UPDATE login_challenges
		SET consumed_at = CURRENT_TIMESTAMP(6)
		WHERE user_id = ?
		  AND consumed_at IS NULL
		`,
		userID,
	)

	if err != nil {
		return err
	}

	if _, err := queries.RevokeAllSessionFamilies(
		ctx,
		userID,
	); err != nil {

		return err
	}

	if err := queries.RevokeAllUserSessions(
		ctx,
		userID,
	); err != nil {

		return err
	}

	return tx.Commit()
}
