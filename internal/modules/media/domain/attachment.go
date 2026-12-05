package domain

import (
	"errors"
	"time"
)

type MediaType string

const (
	MediaTypePhoto    MediaType = "PHOTO"
	MediaTypeVideo    MediaType = "VIDEO"
	MediaTypeDocument MediaType = "DOCUMENT"
)

type Attachment struct {
	ID               int64
	EntryID          int64
	MediaType        MediaType
	StorageKey       string
	OriginalFilename string
	ContentType      string
	SizeBytes        int64
	SortOrder        int32
	UploadedBy       int64
	CreatedAt        time.Time
	DeletedAt        *time.Time
}

var (
	ErrInvalidFilename = errors.New(
		"invalid attachment filename",
	)

	ErrUnsupportedMediaType = errors.New(
		"unsupported attachment media type",
	)

	ErrInvalidFileSize = errors.New(
		"invalid attachment file size",
	)

	ErrFileTooLarge = errors.New(
		"attachment exceeds maximum allowed size",
	)

	ErrAttachmentNotFound = errors.New(
		"attachment not found",
	)

	ErrAttachmentForbidden = errors.New(
		"attachment operation forbidden",
	)

	ErrInvalidFileContent = errors.New(
		"file content does not match its format",
	)

	ErrInvalidEntryID = errors.New(
		"invalid diary entry ID",
	)

	ErrInvalidDiaryID = errors.New(
		"invalid diary ID",
	)

	ErrInvalidActor = errors.New(
		"invalid authenticated user",
	)

	ErrEntryNotFound = errors.New(
		"diary entry not found",
	)

	ErrInvalidAttachmentID = errors.New(
		"invalid attachment ID",
	)
)
