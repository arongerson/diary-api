package service

import (
	"context"
	"errors"
	"fmt"
	"io"

	"diary-api/internal/modules/media/domain"
	"diary-api/internal/platform/storage"
)

type AttachmentReader interface {
	List(
		ctx context.Context,
		actorID int64,
		diaryID int64,
		entryID int64,
	) ([]*domain.Attachment, error)

	Get(
		ctx context.Context,
		actorID int64,
		diaryID int64,
		entryID int64,
		attachmentID int64,
	) (*domain.Attachment, error)
}

type AttachmentContent struct {
	Attachment *domain.Attachment
	File       io.ReadSeekCloser
}

type AttachmentReadService struct {
	repository AttachmentReader
	storage    storage.Storage
}

func NewAttachmentReadService(
	repository AttachmentReader,
	store storage.Storage,
) *AttachmentReadService {

	return &AttachmentReadService{
		repository: repository,
		storage:    store,
	}
}

func (s *AttachmentReadService) List(
	ctx context.Context,
	actorID int64,
	diaryID int64,
	entryID int64,
) ([]*domain.Attachment, error) {

	if err := validateReadIDs(
		actorID,
		diaryID,
		entryID,
	); err != nil {
		return nil, err
	}

	attachments, err := s.repository.List(
		ctx,
		actorID,
		diaryID,
		entryID,
	)

	if err != nil {
		return nil, err
	}

	if attachments == nil {
		attachments = make([]*domain.Attachment, 0)
	}

	return attachments, nil
}

func (s *AttachmentReadService) Open(
	ctx context.Context,
	actorID int64,
	diaryID int64,
	entryID int64,
	attachmentID int64,
) (*AttachmentContent, error) {

	if err := validateReadIDs(
		actorID,
		diaryID,
		entryID,
	); err != nil {
		return nil, err
	}

	if attachmentID <= 0 {
		return nil, domain.ErrInvalidAttachmentID
	}

	attachment, err := s.repository.Get(
		ctx,
		actorID,
		diaryID,
		entryID,
		attachmentID,
	)

	if err != nil {
		return nil, err
	}

	file, err := s.storage.Open(
		ctx,
		attachment.StorageKey,
	)

	if err != nil {

		if errors.Is(err, storage.ErrObjectNotFound) {
			return nil, fmt.Errorf(
				"attachment %d has missing storage object: %w",
				attachment.ID,
				err,
			)
		}

		return nil, err
	}

	return &AttachmentContent{
		Attachment: attachment,
		File:       file,
	}, nil
}

func validateReadIDs(
	actorID int64,
	diaryID int64,
	entryID int64,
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

	return nil
}
