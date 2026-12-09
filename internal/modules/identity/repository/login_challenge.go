package repository

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"errors"
	"time"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/modules/identity/repository/identitydb"
	"diary-api/internal/platform/security"
)

func challengeAccountState(
	passwordHash string,
	encryptedSecret []byte,
) []byte {

	h := sha256.New()

	h.Write([]byte(passwordHash))
	h.Write([]byte{0})
	h.Write(encryptedSecret)

	return h.Sum(nil)
}

func (r *TOTPRepository) CreateChallenge(
	ctx context.Context,
	userID int64,
	expectedPasswordHash string,
	tokenHash []byte,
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

	if !user.TwoFactorEnabled {
		return domain.ErrAccountChanged
	}

	var encryptedSecret []byte

	err = tx.QueryRowContext(
		ctx,
		`SELECT encrypted_secret
		 FROM user_two_factor
		 WHERE user_id = ?
		   AND confirmed_at IS NOT NULL
		 FOR UPDATE`,
		userID,
	).Scan(&encryptedSecret)

	if err != nil {
		return err
	}

	now := time.Now().UTC()

	var failures int64
	var issued int64

	err = tx.QueryRowContext(
		ctx,
		`SELECT COALESCE(SUM(attempts), 0),
		        COUNT(*)
		 FROM login_challenges
		 WHERE user_id = ?
		   AND created_at >= ?`,
		userID,
		now.Add(-domain.TOTPAttemptWindow),
	).Scan(&failures, &issued)

	if err != nil {
		return err
	}

	if failures >= domain.LoginChallengeMaxAttempts ||
		issued >= 10 {

		return domain.ErrTOTPRateLimited
	}

	// Only one outstanding challenge per account.
	_, err = tx.ExecContext(
		ctx,
		`UPDATE login_challenges
		 SET consumed_at = CURRENT_TIMESTAMP(6)
		 WHERE user_id = ?
		   AND consumed_at IS NULL`,
		userID,
	)

	if err != nil {
		return err
	}

	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO login_challenges (
		     user_id,
		     token_hash,
		     account_state_hash,
		     expires_at
		 )
		 VALUES (?, ?, ?, ?)`,
		userID,
		tokenHash,
		challengeAccountState(
			user.PasswordHash,
			encryptedSecret,
		),
		now.Add(domain.LoginChallengeTTL),
	)

	if err != nil {
		return err
	}

	return tx.Commit()
}

func (r *TOTPRepository) CompleteChallenge(
	ctx context.Context,
	tokenHash []byte,
	factor domain.SecondFactor,
	session *domain.Session,
) (*domain.User, error) {

	if err := factor.Validate(); err != nil {
		return nil, err
	}

	// Identify the account before acquiring locks.
	var userID int64

	err := r.db.QueryRowContext(
		ctx,
		`SELECT user_id
		 FROM login_challenges
		 WHERE token_hash = ?`,
		tokenHash,
	).Scan(&userID)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrInvalidLoginChallenge
	}

	if err != nil {
		return nil, err
	}

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return nil, err
	}

	defer tx.Rollback()

	queries := identitydb.New(tx)

	// Always lock the user before other account records.
	row, err := queries.GetUserForUpdate(
		ctx,
		userID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrInvalidLoginChallenge
	}

	if err != nil {
		return nil, err
	}

	user := toDomainUser(row)
	now := time.Now().UTC()

	if user.Locked ||
		!user.TwoFactorEnabled ||
		(user.LockedUntil != nil &&
			now.Before(*user.LockedUntil)) {

		return nil, domain.ErrInvalidLoginChallenge
	}

	var encryptedSecret []byte
	var lastUsedStep sql.NullInt64

	err = tx.QueryRowContext(
		ctx,
		`SELECT encrypted_secret, last_used_step
		 FROM user_two_factor
		 WHERE user_id = ?
		   AND confirmed_at IS NOT NULL
		 FOR UPDATE`,
		userID,
	).Scan(
		&encryptedSecret,
		&lastUsedStep,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrInvalidLoginChallenge
	}

	if err != nil {
		return nil, err
	}

	var challengeID int64
	var accountState []byte
	var attempts int
	var expiresAt time.Time
	var consumedAt sql.NullTime

	err = tx.QueryRowContext(
		ctx,
		`SELECT id,
		        account_state_hash,
		        attempts,
		        expires_at,
		        consumed_at
		 FROM login_challenges
		 WHERE token_hash = ?
		   AND user_id = ?
		 FOR UPDATE`,
		tokenHash,
		userID,
	).Scan(
		&challengeID,
		&accountState,
		&attempts,
		&expiresAt,
		&consumedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrInvalidLoginChallenge
	}

	if err != nil {
		return nil, err
	}

	if consumedAt.Valid ||
		!now.Before(expiresAt) ||
		attempts >= domain.LoginChallengeMaxAttempts {

		return nil, domain.ErrInvalidLoginChallenge
	}

	expectedState := challengeAccountState(
		user.PasswordHash,
		encryptedSecret,
	)

	if subtle.ConstantTimeCompare(
		accountState,
		expectedState,
	) != 1 {

		return nil, domain.ErrInvalidLoginChallenge
	}

	var totalFailures int64

	err = tx.QueryRowContext(
		ctx,
		`SELECT COALESCE(SUM(attempts), 0)
		 FROM login_challenges
		 WHERE user_id = ?
		   AND created_at >= ?`,
		userID,
		now.Add(-domain.TOTPAttemptWindow),
	).Scan(&totalFailures)

	if err != nil {
		return nil, err
	}

	if totalFailures >= domain.LoginChallengeMaxAttempts {
		return nil, domain.ErrTOTPRateLimited
	}

	if err := checkSecondFactorLimit(ctx, tx, userID); err != nil {
		return nil, err
	}
	verificationErr := r.verifyLoginSecondFactor(
		ctx,
		tx,
		queries,
		userID,
		encryptedSecret,
		lastUsedStep,
		factor,
		now,
	)

	if verificationErr != nil {

		if !errors.Is(
			verificationErr,
			domain.ErrInvalidTOTPCode,
		) && !errors.Is(
			verificationErr,
			domain.ErrInvalidRecoveryCode,
		) {

			return nil, verificationErr
		}

		_, err = tx.ExecContext(
			ctx,
			`UPDATE login_challenges
		 SET attempts = attempts + 1
		 WHERE id = ?`,
			challengeID,
		)

		if err != nil {
			return nil, err
		}

		if err := recordSecondFactorFailure(ctx, tx, userID); err != nil {
			return nil, err
		}
		// Persist failed verification attempts.
		if err := tx.Commit(); err != nil {
			return nil, err
		}

		return nil, verificationErr
	}

	// Consume the login challenge.
	_, err = tx.ExecContext(
		ctx,
		`UPDATE login_challenges
		 SET consumed_at = CURRENT_TIMESTAMP(6)
		 WHERE id = ?`,
		challengeID,
	)

	if err != nil {
		return nil, err
	}

	if err := queries.CompleteSuccessfulLogin(
		ctx,
		userID,
	); err != nil {

		return nil, err
	}

	session.UserID = userID

	if err := insertAuthenticatedSession(
		ctx,
		queries,
		session,
	); err != nil {

		return nil, err
	}

	updated, err := queries.GetUserByID(
		ctx,
		userID,
	)

	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return toDomainUser(updated), nil
}

func (r *TOTPRepository) verifyLoginSecondFactor(
	ctx context.Context,
	tx *sql.Tx,
	queries *identitydb.Queries,
	userID int64,
	encryptedSecret []byte,
	lastUsedStep sql.NullInt64,
	factor domain.SecondFactor,
	now time.Time,
) error {

	if factor.UsesRecoveryCode() {

		manager := security.NewRecoveryCodeManager()

		hash, err := manager.Hash(
			factor.RecoveryCode,
		)

		if err != nil {
			return domain.ErrInvalidRecoveryCode
		}

		return consumeRecoveryCode(
			ctx,
			queries,
			userID,
			hash,
		)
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
		factor.TOTPCode,
		now,
	)

	if err != nil {
		return err
	}

	reused := lastUsedStep.Valid &&
		step <= lastUsedStep.Int64

	if !valid || reused {
		return domain.ErrInvalidTOTPCode
	}

	_, err = tx.ExecContext(
		ctx,
		`UPDATE user_two_factor
		 SET last_used_step = ?
		 WHERE user_id = ?`,
		step,
		userID,
	)

	return err
}
