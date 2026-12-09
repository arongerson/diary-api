package repository

import (
	"context"
	"database/sql"
	"diary-api/internal/modules/identity/domain"
	"time"
)

// Caller must hold the user row lock for the entire transaction.
func checkSecondFactorLimit(ctx context.Context, tx *sql.Tx, userID int64) error {
	var count int
	var start sql.NullTime
	if err := tx.QueryRowContext(ctx, `SELECT second_factor_failures, second_factor_window FROM users WHERE id = ? FOR UPDATE`, userID).Scan(&count, &start); err != nil {
		return err
	}
	if start.Valid && time.Now().UTC().Before(start.Time.Add(domain.TOTPAttemptWindow)) && count >= domain.LoginChallengeMaxAttempts {
		return domain.ErrTOTPRateLimited
	}
	return nil
}
func recordSecondFactorFailure(ctx context.Context, tx *sql.Tx, userID int64) error {
	now := time.Now().UTC()
	cutoff := now.Add(-domain.TOTPAttemptWindow)
	_, err := tx.ExecContext(ctx, `UPDATE users SET second_factor_failures = CASE WHEN second_factor_window IS NULL OR second_factor_window <= ? THEN 1 ELSE second_factor_failures+1 END, second_factor_window = CASE WHEN second_factor_window IS NULL OR second_factor_window <= ? THEN ? ELSE second_factor_window END WHERE id = ?`, cutoff, cutoff, now, userID)
	return err
}
