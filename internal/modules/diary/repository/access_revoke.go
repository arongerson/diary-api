package repository

import (
	"context"
	"fmt"

	"diary-api/internal/modules/diary/authorization"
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

	// 1. Load authorization facts under the diary lock.

	authContext, err := loadLockedAuthorization(
		ctx,
		queries,
		actorID,
		diaryID,
	)

	if err != nil {
		return err
	}

	// 2. Apply the centralized policy.

	if err := authorizeAccessManagement(
		authorization.RevokeAccess,
		authContext,
	); err != nil {

		return err
	}

	// 3. Ownership cannot be revoked.

	if targetUserID == authContext.Diary.OwnerID {
		return domain.ErrCannotRevokeOwnerAccess
	}

	// 4. Remove the access grant.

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

	// 5. Verify deletion.

	if affected == 0 {
		return domain.ErrAccessGrantNotFound
	}

	if affected != 1 {
		return fmt.Errorf(
			"unexpected number of deleted grants: %d",
			affected,
		)
	}

	// 6. Commit.

	if err := tx.Commit(); err != nil {
		return fmt.Errorf(
			"commit access revocation transaction: %w",
			err,
		)
	}

	return nil
}
