package domain

import (
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MiB int64 = 1024 * 1024

	DefaultMaxPhotoSize    int64 = 20 * MiB
	DefaultMaxVideoSize    int64 = 200 * MiB
	DefaultMaxDocumentSize int64 = 50 * MiB
)

type AttachmentLimits struct {
	MaxPhotoSize    int64
	MaxVideoSize    int64
	MaxDocumentSize int64
}

func DefaultAttachmentLimits() AttachmentLimits {
	return AttachmentLimits{
		MaxPhotoSize:    DefaultMaxPhotoSize,
		MaxVideoSize:    DefaultMaxVideoSize,
		MaxDocumentSize: DefaultMaxDocumentSize,
	}
}

func (l AttachmentLimits) MaxSize(
	mediaType MediaType,
) int64 {

	switch mediaType {

	case MediaTypePhoto:
		return l.MaxPhotoSize

	case MediaTypeVideo:
		return l.MaxVideoSize

	case MediaTypeDocument:
		return l.MaxDocumentSize

	default:
		return 0
	}
}

type FileFormat struct {
	MediaType   MediaType
	ContentType string
}

var supportedFormats = map[string]FileFormat{
	".jpg": {
		MediaTypePhoto,
		"image/jpeg",
	},
	".jpeg": {
		MediaTypePhoto,
		"image/jpeg",
	},
	".png": {
		MediaTypePhoto,
		"image/png",
	},
	".webp": {
		MediaTypePhoto,
		"image/webp",
	},
	".heic": {
		MediaTypePhoto,
		"image/heic",
	},
	".heif": {
		MediaTypePhoto,
		"image/heif",
	},
	".mp4": {
		MediaTypeVideo,
		"video/mp4",
	},
	".mov": {
		MediaTypeVideo,
		"video/quicktime",
	},
	".webm": {
		MediaTypeVideo,
		"video/webm",
	},
	".pdf": {
		MediaTypeDocument,
		"application/pdf",
	},
}

func ValidateFilename(filename string) error {

	if !utf8.ValidString(filename) {
		return ErrInvalidFilename
	}

	if strings.TrimSpace(filename) == "" ||
		utf8.RuneCountInString(filename) > 255 {
		return ErrInvalidFilename
	}

	if filename == "." || filename == ".." {
		return ErrInvalidFilename
	}

	if strings.ContainsAny(filename, `/\`) {
		return ErrInvalidFilename
	}

	for _, character := range filename {
		if unicode.IsControl(character) {
			return ErrInvalidFilename
		}
	}

	return nil
}

func ResolveFileFormat(
	filename string,
) (FileFormat, error) {

	if err := ValidateFilename(filename); err != nil {
		return FileFormat{}, err
	}

	extension := strings.ToLower(
		filepath.Ext(filename),
	)

	format, exists := supportedFormats[extension]

	if !exists {
		return FileFormat{}, ErrUnsupportedMediaType
	}

	return format, nil
}

func ValidateFileSize(
	mediaType MediaType,
	size int64,
	limits AttachmentLimits,
) error {

	if size <= 0 {
		return ErrInvalidFileSize
	}

	maxSize := limits.MaxSize(mediaType)

	if maxSize <= 0 {
		return ErrUnsupportedMediaType
	}

	if size > maxSize {
		return ErrFileTooLarge
	}

	return nil
}
