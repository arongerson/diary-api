package service

import (
	"context"
	"log/slog"
	"time"

	"diary-api/internal/modules/media/domain"
	"diary-api/internal/platform/storage"
)

type AttachmentDeleter interface {
	Delete(
		ctx context.Context,
		actorID int64,
		diaryID int64,
		entryID int64,
		attachmentID int64,
	) (*domain.Attachment, error)
}

type AttachmentDeleteService struct {
	repository AttachmentDeleter
	storage    storage.Storage
}

func NewAttachmentDeleteService(
	repository AttachmentDeleter,
	store storage.Storage,
) *AttachmentDeleteService {

	return &AttachmentDeleteService{
		repository: repository,
		storage:    store,
	}
}

func (s *AttachmentDeleteService) Delete(
	ctx context.Context,
	actorID int64,
	diaryID int64,
	entryID int64,
	attachmentID int64,
) error {

	if err := validateReadIDs(
		actorID,
		diaryID,
		entryID,
	); err != nil {
		return err
	}

	if attachmentID <= 0 {
		return domain.ErrInvalidAttachmentID
	}

	// Commit the logical deletion before touching
	// the physical file.
	attachment, err := s.repository.Delete(
		ctx,
		actorID,
		diaryID,
		entryID,
		attachmentID,
	)

	if err != nil {
		return err
	}

	// The database transaction has committed.
	// Cleanup should continue even if the client
	// disconnects.
	cleanupCtx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)

	defer cancel()

	if err := s.storage.Delete(
		cleanupCtx,
		attachment.StorageKey,
	); err != nil {

		slog.Error(
			"attachment physical deletion failed",
			"attachmentId", attachment.ID,
			"storageKey", attachment.StorageKey,
			"error", err,
		)

		// Logical deletion succeeded.
		// Physical cleanup can be retried later.
	}

	return nil
}
