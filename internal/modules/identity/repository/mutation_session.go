package repository

import (
	"context"
	"database/sql"
	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/platform/security"
	"errors"
)

// Call after locking the user, before any account mutation. The family
// lock remains held until commit or rollback, serializing revocation.
func revalidateMutationSession(ctx context.Context, tx *sql.Tx, userID int64) error {
	actor, ok := security.UserIDFromContext(ctx)
	family, hasFamily := security.SessionIDFromContext(ctx)
	if !ok || !hasFamily || actor != userID {
		return domain.ErrInvalidCredentials
	}
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM auth_session_families
 WHERE id = ? AND user_id = ? AND revoked_at IS NULL
 AND expires_at > CURRENT_TIMESTAMP(6) FOR UPDATE`, family, userID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrInvalidCredentials
	}
	return err
}
