package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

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

	// 1. Lock the parent diary.

	diary, err := queries.LockDiaryForEntryUpdate(
		ctx,
		diaryID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrEntryNotFound
	}

	if err != nil {
		return fmt.Errorf(
			"lock parent diary: %w",
			err,
		)
	}

	isDiaryOwner := diary.OwnerID == userID
	canWrite := isDiaryOwner

	// 2. Check collaborator permissions.

	if !isDiaryOwner {
		if diary.IsPrivate {
			return domain.ErrEntryNotFound
		}

		access, err :=
			queries.LockDiaryAccessForEntryUpdate(
				ctx,
				diarydb.LockDiaryAccessForEntryUpdateParams{
					DiaryID: diaryID,
					UserID:  userID,
				},
			)

		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrEntryNotFound
		}

		if err != nil {
			return fmt.Errorf(
				"lock diary access: %w",
				err,
			)
		}

		switch string(access.Permission) {
		case "READ":
			canWrite = false

		case "READ_WRITE":
			canWrite = true

		default:
			return domain.ErrEntryNotFound
		}
	}

	// 3. Lock the entry.

	entry, err := queries.LockEntryForUpdate(
		ctx,
		diarydb.LockEntryForUpdateParams{
			EntryID: entryID,
			DiaryID: diaryID,
		},
	)

	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrEntryNotFound
	}

	if err != nil {
		return fmt.Errorf(
			"lock diary entry: %w",
			err,
		)
	}

	// 4. Check visibility.

	if entry.IsPrivate && entry.OwnerID != userID {
		return domain.ErrEntryNotFound
	}

	// 5. Check write permission.

	if !canWrite {
		return domain.ErrEntryDeleteForbidden
	}

	// 6. Collaborators may only delete their own entries.

	if !isDiaryOwner && entry.OwnerID != userID {
		return domain.ErrEntryDeleteForbidden
	}

	// 7. Check the expected version.

	if entry.Version != expectedVersion {
		return domain.ErrEntryVersionConflict
	}

	// 8. Perform soft deletion.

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

	// 9. Commit before reporting success.

	if err := tx.Commit(); err != nil {
		return fmt.Errorf(
			"commit entry deletion: %w",
			err,
		)
	}

	return nil
}
