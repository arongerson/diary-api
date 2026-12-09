package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/go-sql-driver/mysql"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/modules/identity/repository/identitydb"
)

func lockAccountForChange(
	ctx context.Context,
	queries *identitydb.Queries,
	userID int64,
	expectedPasswordHash string,
) (*domain.User, error) {

	row, err := queries.GetUserForUpdate(
		ctx,
		userID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrUserNotFound
	}

	if err != nil {
		return nil, err
	}

	user := toDomainUser(row)

	if user.Locked ||
		(user.LockedUntil != nil &&
			time.Now().UTC().Before(*user.LockedUntil)) {

		return nil, domain.ErrAccountLocked
	}

	if user.PasswordHash != expectedPasswordHash {
		return nil, domain.ErrAccountChanged
	}

	return user, nil
}

func (r *UserRepository) UpdateProfile(
	ctx context.Context,
	userID int64,
	expectedPasswordHash string,
	expectedEmail string,
	changes domain.ProfileChanges,
) (*domain.User, error) {

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return nil, err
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
		return nil, err
	}

	if err := revalidateMutationSession(ctx, tx, user.ID); err != nil {
		return nil, err
	}

	// Reject concurrent email changes.
	if changes.Email != nil &&
		user.Email != expectedEmail {

		return nil, domain.ErrAccountChanged
	}

	if changes.Email != nil &&
		*changes.Email != user.Email {

		if err := verifySensitiveOperation(
			ctx,
			tx,
			user,
			r.sensitiveGuard,
		); err != nil {

			return nil, err
		}

		err = queries.UpdateUserEmail(
			ctx,
			identitydb.UpdateUserEmailParams{
				Email: *changes.Email,
				ID:    userID,
			},
		)

		if err != nil {

			var mysqlErr *mysql.MySQLError

			if errors.As(err, &mysqlErr) &&
				mysqlErr.Number == 1062 {

				return nil, domain.ErrUserAlreadyExists
			}

			return nil, err
		}

		// Invalidate previously issued email
		// verification and password reset codes.
		_, err = tx.ExecContext(
			ctx,
			`UPDATE verification_codes
			 SET consumed_at = CURRENT_TIMESTAMP(6)
			 WHERE user_id = ?
			   AND purpose IN (
			       'EMAIL_VERIFICATION',
			       'PASSWORD_RESET'
			   )
			   AND consumed_at IS NULL`,
			userID,
		)

		if err != nil {
			return nil, err
		}
	}

	if changes.PhoneNumberPresent &&
		!equalOptionalStrings(
			user.PhoneNumber,
			changes.PhoneNumber,
		) {

		var phoneNumber sql.NullString

		if changes.PhoneNumber != nil {
			phoneNumber = sql.NullString{
				String: *changes.PhoneNumber,
				Valid:  true,
			}
		}

		err = queries.UpdateUserPhoneNumber(
			ctx,
			identitydb.UpdateUserPhoneNumberParams{
				PhoneNumber: phoneNumber,
				ID:          userID,
			},
		)

		if err != nil {
			return nil, err
		}

		_, err = tx.ExecContext(
			ctx,
			`UPDATE verification_codes
			 SET consumed_at = CURRENT_TIMESTAMP(6)
			 WHERE user_id = ?
			   AND purpose = 'PHONE_VERIFICATION'
			   AND consumed_at IS NULL`,
			userID,
		)

		if err != nil {
			return nil, err
		}
	}

	row, err := queries.GetUserByID(
		ctx,
		userID,
	)

	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf(
			"commit profile update: %w",
			err,
		)
	}

	return toDomainUser(row), nil
}

func equalOptionalStrings(a, b *string) bool {

	if a == nil || b == nil {
		return a == nil && b == nil
	}

	return *a == *b
}

func (r *UserRepository) DeleteAccount(
	ctx context.Context,
	userID int64,
	expectedPasswordHash string,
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

	if err := verifySensitiveOperation(
		ctx,
		tx,
		user,
		r.sensitiveGuard,
	); err != nil {

		return err
	}

	if err != nil {
		return err
	}

	// Soft-delete the account.
	affected, err := queries.SoftDeleteUser(
		ctx,
		userID,
	)

	if err != nil {
		return err
	}

	if affected != 1 {
		return domain.ErrUserNotFound
	}

	// Revoke all access-token session families.
	_, err = queries.RevokeAllSessionFamilies(
		ctx,
		userID,
	)

	if err != nil {
		return err
	}

	// Revoke all refresh-token records.
	if err := queries.RevokeAllUserSessions(
		ctx,
		userID,
	); err != nil {

		return err
	}

	statements := []struct {
		query string
	}{
		{
			query: `UPDATE diaries
			        SET deleted_at = CURRENT_TIMESTAMP(6)
			        WHERE owner_id = ?
			          AND deleted_at IS NULL`,
		},
		{
			query: `UPDATE diary_entries
			        SET deleted_at = CURRENT_TIMESTAMP(6)
			        WHERE owner_id = ?
			          AND deleted_at IS NULL`,
		},
		{
			query: `DELETE FROM diary_access
			        WHERE user_id = ?`,
		},
		{
			query: `UPDATE verification_codes
			        SET consumed_at = CURRENT_TIMESTAMP(6)
			        WHERE user_id = ?
			          AND consumed_at IS NULL`,
		},
		{
			query: `DELETE FROM user_two_factor
			        WHERE user_id = ?`,
		},
		{
			query: `DELETE FROM recovery_codes
			        WHERE user_id = ?`,
		},
	}

	for _, statement := range statements {

		if _, err := tx.ExecContext(
			ctx,
			statement.query,
			userID,
		); err != nil {

			return fmt.Errorf(
				"account deletion cleanup: %w",
				err,
			)
		}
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

	if err := tx.Commit(); err != nil {
		return fmt.Errorf(
			"commit account deletion: %w",
			err,
		)
	}

	return nil
}
