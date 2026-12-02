package repository

import (
	"context"
	"fmt"

	"diary-api/internal/modules/diary/authorization"
	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/repository/diarydb"
)

func (r *EntryRepository) Delete(
	ctx context.Context,
	userID int64,
	diaryID int64,
	entryID int64,
	expectedVersion int64,
) error {

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return fmt.Errorf(
			"begin entry deletion transaction: %w",
			err,
		)
	}

	defer tx.Rollback()

	queries := r.queries.WithTx(tx)

	// 1. Lock diary, permission and entry records.

	authContext, entry, err :=
		loadLockedEntryAuthorization(
			ctx,
			queries,
			userID,
			diaryID,
			entryID,
		)

	if err != nil {
		return err
	}

	// 2. Apply centralized deletion authorization.

	if err := authorizeEntryMutation(
		authorization.DeleteEntry,
		authContext,
	); err != nil {

		return err
	}

	// 3. Verify the expected version.

	if entry.Version != expectedVersion {
		return domain.ErrEntryVersionConflict
	}

	// 4. Perform soft deletion.

	affected, err := queries.SoftDeleteDiaryEntry(
		ctx,
		diarydb.SoftDeleteDiaryEntryParams{
			UpdatedBy:       userID,
			EntryID:         entryID,
			DiaryID:         diaryID,
			ExpectedVersion: expectedVersion,
		},
	)

	if err != nil {
		return fmt.Errorf(
			"soft delete diary entry: %w",
			err,
		)
	}

	if affected != 1 {
		return domain.ErrEntryVersionConflict
	}

	// 5. Commit before reporting success.

	if err := tx.Commit(); err != nil {
		return fmt.Errorf(
			"commit entry deletion: %w",
			err,
		)
	}

	return nil
}
