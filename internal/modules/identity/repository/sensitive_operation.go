package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/modules/identity/repository/identitydb"
	"diary-api/internal/platform/security"
)

type SensitiveOperationGuard struct {
	cipher *security.SecretCipher
	totp   *security.TOTPManager
}

func NewSensitiveOperationGuard(
	cipher *security.SecretCipher,
	totp *security.TOTPManager,
) *SensitiveOperationGuard {

	return &SensitiveOperationGuard{
		cipher: cipher,
		totp:   totp,
	}
}

func (g *SensitiveOperationGuard) Verify(
	ctx context.Context,
	tx *sql.Tx,
	user *domain.User,
) error {

	return g.VerifyFactor(
		ctx,
		tx,
		user,
		domain.SecondFactor{
			TOTPCode: domain.TOTPCodeFromContext(ctx),
		},
	)
}

func (g *SensitiveOperationGuard) VerifyFactor(
	ctx context.Context,
	tx *sql.Tx,
	user *domain.User,
	factor domain.SecondFactor,
) error {

	if !user.TwoFactorEnabled {
		return nil
	}

	if g == nil ||
		g.cipher == nil ||
		g.totp == nil {

		return fmt.Errorf(
			"sensitive operation guard not configured",
		)
	}

	if err := factor.Validate(); err != nil {
		return err
	}

	var encryptedSecret []byte
	var lastUsedStep sql.NullInt64
	var failedAttempts int
	var windowStartedAt sql.NullTime

	err := tx.QueryRowContext(
		ctx,
		`
		SELECT
			encrypted_secret,
			last_used_step,
			sensitive_failed_attempts,
			sensitive_window_started_at
		FROM user_two_factor
		WHERE user_id = ?
		  AND confirmed_at IS NOT NULL
		FOR UPDATE
		`,
		user.ID,
	).Scan(
		&encryptedSecret,
		&lastUsedStep,
		&failedAttempts,
		&windowStartedAt,
	)

	if err != nil {
		return fmt.Errorf(
			"load confirmed TOTP enrollment: %w",
			err,
		)
	}

	now := time.Now().UTC()
	windowStart := now

	if windowStartedAt.Valid &&
		now.Before(
			windowStartedAt.Time.Add(
				15*time.Minute,
			),
		) {

		windowStart = windowStartedAt.Time

	} else {
		failedAttempts = 0
	}

	if failedAttempts >= 5 {
		return domain.ErrTOTPRateLimited
	}

	if err := checkSecondFactorLimit(ctx, tx, user.ID); err != nil {
		return err
	}
	var verificationErr error

	if factor.UsesRecoveryCode() {

		manager := security.NewRecoveryCodeManager()

		hash, err := manager.Hash(
			factor.RecoveryCode,
		)

		if err != nil {

			verificationErr =
				domain.ErrInvalidRecoveryCode

		} else {

			verificationErr = consumeRecoveryCode(
				ctx,
				identitydb.New(tx),
				user.ID,
				hash,
			)
		}

	} else {

		secret, err := g.cipher.Decrypt(
			user.ID,
			encryptedSecret,
		)

		if err != nil {
			return fmt.Errorf(
				"decrypt TOTP secret: %w",
				err,
			)
		}

		step, valid, err := g.totp.Validate(
			secret,
			factor.TOTPCode,
			now,
		)

		if err != nil {
			return err
		}

		switch {

		case !valid:

			verificationErr =
				domain.ErrInvalidTOTPCode

		case lastUsedStep.Valid &&
			step <= lastUsedStep.Int64:

			verificationErr =
				domain.ErrTOTPCodeReused

		default:

			_, err = tx.ExecContext(
				ctx,
				`
				UPDATE user_two_factor
				SET last_used_step = ?
				WHERE user_id = ?
				`,
				step,
				user.ID,
			)

			if err != nil {
				return err
			}
		}
	}

	if verificationErr != nil {

		if !isSecondFactorFailure(
			verificationErr,
		) {

			return verificationErr
		}

		_, err := tx.ExecContext(
			ctx,
			`
			UPDATE user_two_factor
			SET
				sensitive_failed_attempts = ?,
				sensitive_window_started_at = ?
			WHERE user_id = ?
			`,
			failedAttempts+1,
			windowStart,
			user.ID,
		)

		if err != nil {
			return err
		}

		if err := recordSecondFactorFailure(ctx, tx, user.ID); err != nil {
			return err
		}
		return verificationErr
	}

	_, err = tx.ExecContext(
		ctx,
		`
		UPDATE user_two_factor
		SET
			sensitive_failed_attempts = 0,
			sensitive_window_started_at = NULL
		WHERE user_id = ?
		`,
		user.ID,
	)

	return err
}

func verifySensitiveOperation(
	ctx context.Context,
	tx *sql.Tx,
	user *domain.User,
	guard *SensitiveOperationGuard,
) error {

	return verifySensitiveFactor(
		ctx,
		tx,
		user,
		guard,
		domain.SecondFactor{
			TOTPCode: domain.TOTPCodeFromContext(ctx),
		},
	)
}

func verifySensitiveFactor(
	ctx context.Context,
	tx *sql.Tx,
	user *domain.User,
	guard *SensitiveOperationGuard,
	factor domain.SecondFactor,
) error {

	err := guard.VerifyFactor(
		ctx,
		tx,
		user,
		factor,
	)

	if isSecondFactorFailure(err) {

		// Persist failed verification attempts.
		if commitErr := tx.Commit(); commitErr != nil {
			return commitErr
		}
	}

	return err
}

func isSecondFactorFailure(err error) bool {

	return errors.Is(
		err,
		domain.ErrInvalidTOTPCode,
	) || errors.Is(
		err,
		domain.ErrTOTPCodeReused,
	) || errors.Is(
		err,
		domain.ErrInvalidRecoveryCode,
	)
}
