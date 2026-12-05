package service

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"diary-api/internal/modules/media/domain"
	"diary-api/internal/platform/storage"
)

type uploadRepositoryStub struct {
	authorizeErr error
	createErr    error
	created      *domain.Attachment
}

func (r *uploadRepositoryStub) AuthorizeUpload(
	_ context.Context,
	_ int64,
	_ int64,
	_ int64,
) error {

	return r.authorizeErr
}

func (r *uploadRepositoryStub) Create(
	_ context.Context,
	_ int64,
	attachment *domain.Attachment,
) (*domain.Attachment, error) {

	if r.createErr != nil {
		return nil, r.createErr
	}

	attachment.ID = 1

	r.created = attachment

	return attachment, nil
}

func TestUploadService(t *testing.T) {

	databaseErr := errors.New("database unavailable")

	tests := []struct {
		name         string
		content      string
		authorizeErr error
		createErr    error
		wantErr      error
	}{
		{
			name:    "successful_pdf_upload",
			content: "%PDF-1.7\nExample PDF content",
		},
		{
			name:    "invalid_file_content",
			content: "Not a PDF",
			wantErr: domain.ErrInvalidFileContent,
		},
		{
			name:         "unauthorized_upload",
			content:      "%PDF-1.7\n",
			authorizeErr: domain.ErrAttachmentForbidden,
			wantErr:      domain.ErrAttachmentForbidden,
		},
		{
			name:      "database_failure_cleanup",
			content:   "%PDF-1.7\nExample PDF content",
			createErr: databaseErr,
			wantErr:   databaseErr,
		},
		{
			name:    "empty_file",
			content: "",
			wantErr: domain.ErrInvalidFileSize,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			root := t.TempDir()

			store, err := storage.NewLocalStorage(root)

			if err != nil {
				t.Fatal(err)
			}

			repo := &uploadRepositoryStub{
				authorizeErr: tt.authorizeErr,
				createErr:    tt.createErr,
			}

			uploadService := NewUploadService(
				repo,
				store,
				domain.DefaultAttachmentLimits(),
			)

			result, err := uploadService.Upload(
				t.Context(),
				UploadInput{
					ActorID:  1,
					DiaryID:  2,
					EntryID:  3,
					Filename: "receipt.pdf",
					Source: strings.NewReader(
						tt.content,
					),
				},
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected %v, got %v",
					tt.wantErr,
					err,
				)
			}

			files, err := os.ReadDir(root)

			if err != nil {
				t.Fatal(err)
			}

			if tt.wantErr != nil {

				if result != nil {
					t.Error("expected nil attachment")
				}

				if len(files) != 0 {
					t.Error("unexpected stored files")
				}

				return
			}

			if result == nil {
				t.Fatal("expected attachment")
			}

			if result.MediaType != domain.MediaTypeDocument {
				t.Error("expected DOCUMENT media type")
			}

			if result.SizeBytes != int64(len(tt.content)) {
				t.Error("incorrect file size")
			}

			if len(files) != 1 {
				t.Fatal("expected one stored file")
			}

			file, err := store.Open(
				t.Context(),
				result.StorageKey,
			)

			if err != nil {
				t.Fatal(err)
			}

			defer file.Close()

			content, err := io.ReadAll(file)

			if err != nil {
				t.Fatal(err)
			}

			if string(content) != tt.content {
				t.Error("stored file content was modified")
			}
		})
	}
}
