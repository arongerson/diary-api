package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/repository/diarydb"
)

func (r *AccessRepository) Revoke(
	ctx context.Context,
	actorID int64,
	diaryID int64,
	targetUserID int64,
) error {

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return fmt.Errorf(
			"begin access revocation transaction: %w",
			err,
		)
	}

	defer tx.Rollback()

	queries := r.queries.WithTx(tx)

	// 1. Lock the parent diary.

	diary, err := queries.LockDiaryForEntryUpdate(
		ctx,
		diaryID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrDiaryNotFound
	}

	if err != nil {
		return fmt.Errorf(
			"lock diary for access revocation: %w",
			err,
		)
	}

	// 2. Verify diary ownership.

	if diary.OwnerID != actorID {

		if diary.IsPrivate {
			return domain.ErrDiaryNotFound
		}

		actorAccess, err :=
			queries.LockDiaryAccessForEntryUpdate(
				ctx,
				diarydb.LockDiaryAccessForEntryUpdateParams{
					DiaryID: diaryID,
					UserID:  actorID,
				},
			)

		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrDiaryNotFound
		}

		if err != nil {
			return fmt.Errorf(
				"check access revocation authorization: %w",
				err,
			)
		}

		permission := domain.AccessPermission(
			actorAccess.Permission,
		)

		if permission.IsValid() {
			return domain.ErrAccessManagementForbidden
		}

		return domain.ErrDiaryNotFound
	}

	// 3. Ownership cannot be revoked.

	if targetUserID == diary.OwnerID {
		return domain.ErrCannotRevokeOwnerAccess
	}

	// 4. Delete the existing access grant.

	affected, err := queries.DeleteDiaryAccess(
		ctx,
		diarydb.DeleteDiaryAccessParams{
			DiaryID: diaryID,
			UserID:  targetUserID,
		},
	)

	if err != nil {
		return fmt.Errorf(
			"delete diary access grant: %w",
			err,
		)
	}

	// 5. Verify the deletion.

	if affected == 0 {
		return domain.ErrAccessGrantNotFound
	}

	if affected != 1 {
		return fmt.Errorf(
			"unexpected number of deleted grants: %d",
			affected,
		)
	}

	// 6. Commit the transaction.

	if err := tx.Commit(); err != nil {
		return fmt.Errorf(
			"commit access revocation transaction: %w",
			err,
		)
	}

	return nil
}
