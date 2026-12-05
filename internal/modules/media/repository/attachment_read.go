package repository

import (
	"context"
	"database/sql"
	"errors"

	"diary-api/internal/modules/diary/authorization"
	"diary-api/internal/modules/media/domain"
	"diary-api/internal/modules/media/repository/mediadb"
)

func (r *AttachmentRepository) List(
	ctx context.Context,
	actorID int64,
	diaryID int64,
	entryID int64,
) ([]*domain.Attachment, error) {

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return nil, err
	}

	defer tx.Rollback()

	if err := authorizeEntryOperation(
		ctx,
		tx,
		actorID,
		diaryID,
		entryID,
		authorization.ViewEntry,
	); err != nil {
		return nil, err
	}

	queries := mediadb.New(tx)

	rows, err := queries.ListEntryAttachments(
		ctx,
		entryID,
	)

	if err != nil {
		return nil, err
	}

	attachments := make(
		[]*domain.Attachment,
		0,
		len(rows),
	)

	for _, row := range rows {
		attachments = append(
			attachments,
			toDomainAttachment(row),
		)
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return attachments, nil
}

func (r *AttachmentRepository) Get(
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

	if err := authorizeEntryOperation(
		ctx,
		tx,
		actorID,
		diaryID,
		entryID,
		authorization.ViewEntry,
	); err != nil {
		return nil, err
	}

	queries := mediadb.New(tx)

	row, err := queries.GetEntryAttachmentByID(
		ctx,
		mediadb.GetEntryAttachmentByIDParams{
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

	attachment := toDomainAttachment(row)

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return attachment, nil
}

func toDomainAttachment(
	row mediadb.EntryAttachment,
) *domain.Attachment {

	attachment := &domain.Attachment{
		ID:               row.ID,
		EntryID:          row.EntryID,
		MediaType:        domain.MediaType(row.MediaType),
		StorageKey:       row.StorageKey,
		OriginalFilename: row.OriginalFilename,
		ContentType:      row.ContentType,
		SizeBytes:        row.SizeBytes,
		SortOrder:        row.SortOrder,
		UploadedBy:       row.UploadedBy,
		CreatedAt:        row.CreatedAt.UTC(),
	}

	if row.DeletedAt.Valid {
		deletedAt := row.DeletedAt.Time.UTC()
		attachment.DeletedAt = &deletedAt
	}

	return attachment
}
