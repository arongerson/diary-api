package domain

import (
	"errors"
	"testing"
)

func TestResolveFileFormat(t *testing.T) {

	tests := []struct {
		name        string
		filename    string
		mediaType   MediaType
		contentType string
		wantErr     error
	}{
		{
			name:        "jpeg_photo",
			filename:    "vacation.jpg",
			mediaType:   MediaTypePhoto,
			contentType: "image/jpeg",
		},
		{
			name:        "iphone_photo",
			filename:    "IMG_1001.HEIC",
			mediaType:   MediaTypePhoto,
			contentType: "image/heic",
		},
		{
			name:        "video",
			filename:    "family.mp4",
			mediaType:   MediaTypeVideo,
			contentType: "video/mp4",
		},
		{
			name:        "pdf_document",
			filename:    "Travel receipt.PDF",
			mediaType:   MediaTypeDocument,
			contentType: "application/pdf",
		},
		{
			name:     "unsupported_format",
			filename: "program.exe",
			wantErr:  ErrUnsupportedMediaType,
		},
		{
			name:     "path_traversal",
			filename: "../receipt.pdf",
			wantErr:  ErrInvalidFilename,
		},
		{
			name:     "empty_filename",
			filename: "",
			wantErr:  ErrInvalidFilename,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			format, err := ResolveFileFormat(
				tt.filename,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected error %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if tt.wantErr != nil {
				return
			}

			if format.MediaType != tt.mediaType {
				t.Errorf(
					"expected media type %q, got %q",
					tt.mediaType,
					format.MediaType,
				)
			}

			if format.ContentType != tt.contentType {
				t.Errorf(
					"expected content type %q, got %q",
					tt.contentType,
					format.ContentType,
				)
			}
		})
	}
}

func TestValidateFileSize(t *testing.T) {

	limits := DefaultAttachmentLimits()

	tests := []struct {
		name      string
		mediaType MediaType
		size      int64
		wantErr   error
	}{
		{
			name:      "valid_photo",
			mediaType: MediaTypePhoto,
			size:      5 * MiB,
		},
		{
			name:      "valid_video",
			mediaType: MediaTypeVideo,
			size:      150 * MiB,
		},
		{
			name:      "pdf_at_limit",
			mediaType: MediaTypeDocument,
			size:      50 * MiB,
		},
		{
			name:      "oversized_pdf",
			mediaType: MediaTypeDocument,
			size:      50*MiB + 1,
			wantErr:   ErrFileTooLarge,
		},
		{
			name:      "empty_file",
			mediaType: MediaTypePhoto,
			size:      0,
			wantErr:   ErrInvalidFileSize,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			err := ValidateFileSize(
				tt.mediaType,
				tt.size,
				limits,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected error %v, got %v",
					tt.wantErr,
					err,
				)
			}
		})
	}
}
