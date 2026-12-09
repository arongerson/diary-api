package repository

import (
	"context"
	"database/sql"
	"log/slog"
	"time"
)

// RunAuthCleanup retains all tokens belonging to unexpired session families.
func RunAuthCleanup(ctx context.Context, db *sql.DB) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		cleanupCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := cleanupAuthRecords(cleanupCtx, db, time.Now().UTC().Add(-7*24*time.Hour))
		cancel()
		if err != nil && ctx.Err() == nil {
			slog.Warn("authentication cleanup failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func cleanupAuthRecords(ctx context.Context, db *sql.DB, cutoff time.Time) error {
	for _, query := range []string{
		"DELETE FROM verification_codes WHERE expires_at < ? LIMIT 500",
		"DELETE FROM login_challenges WHERE expires_at < ? LIMIT 500",
		"DELETE FROM auth_session_families WHERE expires_at < ? LIMIT 500",
	} {
		for {
			result, err := db.ExecContext(ctx, query, cutoff)
			if err != nil {
				return err
			}
			n, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if n < 500 {
				break
			}
		}
	}
	return nil
}
