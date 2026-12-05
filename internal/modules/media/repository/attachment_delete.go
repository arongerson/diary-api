package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"diary-api/internal/modules/diary/authorization"
	"diary-api/internal/modules/media/domain"
	"diary-api/internal/modules/media/repository/mediadb"
)

func (r *AttachmentRepository) Delete(
	ctx context.Context,
	actorID int64,
	diaryID int64,
	entryID int64,
	attachmentID int64,
) (*domain.Attachment, error) {

	if attachmentID <= 0 {
		return nil, domain.ErrInvalidAttachmentID
	}

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return nil, err
	}

	defer tx.Rollback()

	// Verify entry visibility and write permissions.
	if err := authorizeEntryOperation(
		ctx,
		tx,
		actorID,
		diaryID,
		entryID,
		authorization.UpdateEntry,
	); err != nil {
		return nil, err
	}

	queries := mediadb.New(tx)

	row, err := queries.GetEntryAttachmentForUpdate(
		ctx,
		mediadb.GetEntryAttachmentForUpdateParams{
			EntryID: entryID,
			ID:      attachmentID,
		},
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrAttachmentNotFound
	}

	if err != nil {
		return nil, err
	}

	// Users may delete their own attachments.
	// Deleting another user's attachment requires
	// ownership of the parent diary.
	if row.UploadedBy != actorID {

		var diaryOwnerID int64

		err := tx.QueryRowContext(
			ctx,
			`SELECT owner_id
			 FROM diaries
			 WHERE id = ?
			 FOR UPDATE`,
			diaryID,
		).Scan(&diaryOwnerID)

		if err != nil {
			return nil, err
		}

		if diaryOwnerID != actorID {
			return nil, domain.ErrAttachmentForbidden
		}
	}

	affected, err := queries.SoftDeleteAttachment(
		ctx,
		mediadb.SoftDeleteAttachmentParams{
			EntryID: entryID,
			ID:      attachmentID,
		},
	)

	if err != nil {
		return nil, err
	}

	if affected != 1 {
		return nil, domain.ErrAttachmentNotFound
	}

	attachment := toDomainAttachment(row)

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf(
			"%w: %v",
			ErrCommitUncertain,
			err,
		)
	}

	return attachment, nil
}
