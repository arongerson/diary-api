package service

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"diary-api/internal/modules/media/domain"
	"diary-api/internal/modules/media/repository"
	"diary-api/internal/platform/storage"
)

type AttachmentWriter interface {
	AuthorizeUpload(
		ctx context.Context,
		actorID int64,
		diaryID int64,
		entryID int64,
	) error

	Create(
		ctx context.Context,
		diaryID int64,
		attachment *domain.Attachment,
	) (*domain.Attachment, error)
}

type UploadInput struct {
	ActorID  int64
	DiaryID  int64
	EntryID  int64
	Filename string
	Source   io.Reader
}

type UploadService struct {
	repository AttachmentWriter
	storage    storage.Storage
	limits     domain.AttachmentLimits
}

func NewUploadService(
	repository AttachmentWriter,
	store storage.Storage,
	limits domain.AttachmentLimits,
) *UploadService {

	return &UploadService{
		repository: repository,
		storage:    store,
		limits:     limits,
	}
}

func (s *UploadService) Authorize(
	ctx context.Context,
	actorID int64,
	diaryID int64,
	entryID int64,
) error {

	return s.repository.AuthorizeUpload(
		ctx,
		actorID,
		diaryID,
		entryID,
	)
}

func (s *UploadService) Upload(
	ctx context.Context,
	input UploadInput,
) (*domain.Attachment, error) {

	if err := s.Authorize(
		ctx,
		input.ActorID,
		input.DiaryID,
		input.EntryID,
	); err != nil {
		return nil, err
	}

	format, err := domain.ResolveFileFormat(
		input.Filename,
	)

	if err != nil {
		return nil, err
	}

	if input.Source == nil {
		return nil, domain.ErrInvalidFileSize
	}

	maxBytes := s.limits.MaxSize(format.MediaType)

	if maxBytes <= 0 {
		return nil, domain.ErrUnsupportedMediaType
	}

	reader := bufio.NewReaderSize(
		input.Source,
		domain.SignatureReadSize,
	)

	header, err := reader.Peek(
		domain.SignatureReadSize,
	)

	if err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf(
			"read attachment header: %w",
			err,
		)
	}

	if len(header) == 0 {
		return nil, domain.ErrInvalidFileSize
	}

	if err := domain.ValidateFileSignature(
		format,
		header,
	); err != nil {
		return nil, err
	}

	key, err := storage.GenerateKey()

	if err != nil {
		return nil, err
	}

	info, err := s.storage.Save(
		ctx,
		key,
		reader,
		maxBytes,
	)

	if err != nil {

		switch {

		case errors.Is(err, storage.ErrSizeLimitExceeded):
			return nil, domain.ErrFileTooLarge

		case errors.Is(err, storage.ErrEmptyObject):
			return nil, domain.ErrInvalidFileSize

		default:
			return nil, err
		}
	}

	attachment := &domain.Attachment{
		EntryID:          input.EntryID,
		MediaType:        format.MediaType,
		StorageKey:       info.Key,
		OriginalFilename: input.Filename,
		ContentType:      format.ContentType,
		SizeBytes:        info.SizeBytes,
		UploadedBy:       input.ActorID,
	}

	created, err := s.repository.Create(
		ctx,
		input.DiaryID,
		attachment,
	)

	if err != nil {

		if errors.Is(err, repository.ErrCommitUncertain) {

			slog.Error(
				"attachment commit outcome uncertain",
				"storageKey", info.Key,
			)

			return nil, err
		}

		// The request context may already be cancelled.
		// Use a separate bounded context for cleanup.
		cleanupCtx, cancel := context.WithTimeout(
			context.Background(),
			10*time.Second,
		)

		defer cancel()

		if cleanupErr := s.storage.Delete(
			cleanupCtx,
			info.Key,
		); cleanupErr != nil {

			slog.Error(
				"attachment cleanup failed",
				"storageKey", info.Key,
				"error", cleanupErr,
			)
		}

		return nil, err
	}

	return created, nil
}
