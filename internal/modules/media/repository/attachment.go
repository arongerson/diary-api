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

type AttachmentRepository struct {
	db *sql.DB
}

func NewAttachmentRepository(
	db *sql.DB,
) *AttachmentRepository {

	return &AttachmentRepository{
		db: db,
	}
}

// ErrCommitUncertain indicates that we cannot safely
// determine whether the database commit succeeded.
var ErrCommitUncertain = errors.New(
	"attachment commit outcome uncertain",
)

func (r *AttachmentRepository) AuthorizeUpload(
	ctx context.Context,
	actorID int64,
	diaryID int64,
	entryID int64,
) error {

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return err
	}

	defer tx.Rollback()

	if err := authorizeUpload(
		ctx,
		tx,
		actorID,
		diaryID,
		entryID,
	); err != nil {
		return err
	}

	return tx.Commit()
}

func authorizeEntryOperation(
	ctx context.Context,
	tx *sql.Tx,
	actorID int64,
	diaryID int64,
	entryID int64,
	operation authorization.Operation,
) error {

	if actorID <= 0 {
		return domain.ErrInvalidActor
	}

	if diaryID <= 0 {
		return domain.ErrInvalidDiaryID
	}

	if entryID <= 0 {
		return domain.ErrInvalidEntryID
	}

	var diaryFacts authorization.DiaryFacts

	err := tx.QueryRowContext(
		ctx,
		`SELECT owner_id, is_private
		 FROM diaries
		 WHERE id = ?
		   AND deleted_at IS NULL
		 FOR UPDATE`,
		diaryID,
	).Scan(
		&diaryFacts.OwnerID,
		&diaryFacts.IsPrivate,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrEntryNotFound
	}

	if err != nil {
		return err
	}

	if actorID != diaryFacts.OwnerID &&
		!diaryFacts.IsPrivate {

		err = tx.QueryRowContext(
			ctx,
			`SELECT permission
			 FROM diary_access
			 WHERE diary_id = ?
			   AND user_id = ?
			 FOR UPDATE`,
			diaryID,
			actorID,
		).Scan(
			&diaryFacts.GrantedPermission,
		)

		if err != nil &&
			!errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}

	permission := authorization.ResolvePermission(
		actorID,
		diaryFacts,
	)

	if !permission.CanRead() {
		return domain.ErrEntryNotFound
	}

	var entryFacts authorization.EntryFacts

	err = tx.QueryRowContext(
		ctx,
		`SELECT owner_id, is_private
		 FROM diary_entries
		 WHERE id = ?
		   AND diary_id = ?
		   AND deleted_at IS NULL
		 FOR UPDATE`,
		entryID,
		diaryID,
	).Scan(
		&entryFacts.OwnerID,
		&entryFacts.IsPrivate,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrEntryNotFound
	}

	if err != nil {
		return err
	}

	decision := authorization.Authorize(
		operation,
		authorization.Context{
			ActorID: actorID,
			Diary:   diaryFacts,
			Entry:   &entryFacts,
		},
	)

	switch decision {

	case authorization.Allow:
		return nil

	case authorization.DenyNotFound:
		return domain.ErrEntryNotFound

	default:
		return domain.ErrAttachmentForbidden
	}
}

func authorizeUpload(
	ctx context.Context,
	tx *sql.Tx,
	actorID int64,
	diaryID int64,
	entryID int64,
) error {

	return authorizeEntryOperation(
		ctx,
		tx,
		actorID,
		diaryID,
		entryID,
		authorization.UpdateEntry,
	)
}

func (r *AttachmentRepository) Create(
	ctx context.Context,
	diaryID int64,
	attachment *domain.Attachment,
) (*domain.Attachment, error) {

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return nil, err
	}

	defer tx.Rollback()

	// Recheck permissions after the file upload.
	if err := authorizeUpload(
		ctx,
		tx,
		attachment.UploadedBy,
		diaryID,
		attachment.EntryID,
	); err != nil {
		return nil, err
	}

	queries := mediadb.New(tx)

	// The entry row is locked, so concurrent uploads
	// through this repository are serialized.
	var sortOrder int32

	err = tx.QueryRowContext(
		ctx,
		`SELECT COALESCE(MAX(sort_order), -1) + 1
		 FROM entry_attachments
		 WHERE entry_id = ?
		   AND deleted_at IS NULL`,
		attachment.EntryID,
	).Scan(&sortOrder)

	if err != nil {
		return nil, err
	}

	id, err := queries.CreateAttachment(
		ctx,
		mediadb.CreateAttachmentParams{
			EntryID: attachment.EntryID,

			MediaType: mediadb.EntryAttachmentsMediaType(
				attachment.MediaType,
			),

			StorageKey:       attachment.StorageKey,
			OriginalFilename: attachment.OriginalFilename,
			ContentType:      attachment.ContentType,
			SizeBytes:        attachment.SizeBytes,
			SortOrder:        sortOrder,
			UploadedBy:       attachment.UploadedBy,
		},
	)

	if err != nil {
		return nil, err
	}

	row, err := queries.GetAttachmentByID(ctx, id)

	if err != nil {
		return nil, err
	}

	created := toDomainAttachment(row)

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf(
			"%w: %v",
			ErrCommitUncertain,
			err,
		)
	}

	return created, nil
}
