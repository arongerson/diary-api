package service

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"diary-api/internal/modules/media/domain"
	"diary-api/internal/platform/storage"
)

type attachmentReaderStub struct {
	items      []*domain.Attachment
	attachment *domain.Attachment
	err        error
}

func (r *attachmentReaderStub) List(
	_ context.Context,
	_ int64,
	_ int64,
	_ int64,
) ([]*domain.Attachment, error) {

	return r.items, r.err
}

func (r *attachmentReaderStub) Get(
	_ context.Context,
	_ int64,
	_ int64,
	_ int64,
	_ int64,
) (*domain.Attachment, error) {

	return r.attachment, r.err
}

func TestAttachmentReadServiceList(t *testing.T) {

	t.Run("empty_list", func(t *testing.T) {

		readService := NewAttachmentReadService(
			&attachmentReaderStub{},
			nil,
		)

		items, err := readService.List(
			t.Context(),
			1,
			2,
			3,
		)

		if err != nil {
			t.Fatal(err)
		}

		if items == nil || len(items) != 0 {
			t.Fatal("expected non-nil empty list")
		}
	})

	t.Run("successful_list", func(t *testing.T) {

		repo := &attachmentReaderStub{
			items: []*domain.Attachment{
				{ID: 10},
				{ID: 11},
			},
		}

		readService := NewAttachmentReadService(
			repo,
			nil,
		)

		items, err := readService.List(
			t.Context(),
			1,
			2,
			3,
		)

		if err != nil {
			t.Fatal(err)
		}

		if len(items) != 2 ||
			items[0].ID != 10 ||
			items[1].ID != 11 {

			t.Fatal("unexpected attachment list")
		}
	})

	t.Run("inaccessible_entry", func(t *testing.T) {

		readService := NewAttachmentReadService(
			&attachmentReaderStub{
				err: domain.ErrEntryNotFound,
			},
			nil,
		)

		items, err := readService.List(
			t.Context(),
			1,
			2,
			3,
		)

		if !errors.Is(err, domain.ErrEntryNotFound) {
			t.Fatalf("unexpected error: %v", err)
		}

		if items != nil {
			t.Fatal("unexpected attachment list")
		}
	})
}

func TestAttachmentReadServiceOpen(t *testing.T) {

	t.Run("successful_retrieval", func(t *testing.T) {

		store, err := storage.NewLocalStorage(
			t.TempDir(),
		)

		if err != nil {
			t.Fatal(err)
		}

		key, err := storage.GenerateKey()

		if err != nil {
			t.Fatal(err)
		}

		original := "%PDF-1.7\nExample PDF content"

		info, err := store.Save(
			t.Context(),
			key,
			strings.NewReader(original),
			1024,
		)

		if err != nil {
			t.Fatal(err)
		}

		repo := &attachmentReaderStub{
			attachment: &domain.Attachment{
				ID:          10,
				EntryID:     3,
				StorageKey:  key,
				SizeBytes:   info.SizeBytes,
				MediaType:   domain.MediaTypeDocument,
				ContentType: "application/pdf",
			},
		}

		readService := NewAttachmentReadService(
			repo,
			store,
		)

		content, err := readService.Open(
			t.Context(),
			1,
			2,
			3,
			10,
		)

		if err != nil {
			t.Fatal(err)
		}

		defer content.File.Close()

		actual, err := io.ReadAll(content.File)

		if err != nil {
			t.Fatal(err)
		}

		if string(actual) != original {
			t.Fatal("retrieved content differs from original")
		}
	})

	t.Run("inaccessible_attachment", func(t *testing.T) {

		readService := NewAttachmentReadService(
			&attachmentReaderStub{
				err: domain.ErrAttachmentNotFound,
			},
			nil,
		)

		content, err := readService.Open(
			t.Context(),
			1,
			2,
			3,
			10,
		)

		if !errors.Is(err, domain.ErrAttachmentNotFound) {
			t.Fatalf("unexpected error: %v", err)
		}

		if content != nil {
			t.Fatal("unexpected attachment content")
		}
	})

	t.Run("missing_storage_object", func(t *testing.T) {

		store, err := storage.NewLocalStorage(
			t.TempDir(),
		)

		if err != nil {
			t.Fatal(err)
		}

		key, err := storage.GenerateKey()

		if err != nil {
			t.Fatal(err)
		}

		readService := NewAttachmentReadService(
			&attachmentReaderStub{
				attachment: &domain.Attachment{
					ID:         10,
					StorageKey: key,
				},
			},
			store,
		)

		content, err := readService.Open(
			t.Context(),
			1,
			2,
			3,
			10,
		)

		if !errors.Is(err, storage.ErrObjectNotFound) {
			t.Fatalf("unexpected error: %v", err)
		}

		if content != nil {
			t.Fatal("unexpected attachment content")
		}
	})

	t.Run("invalid_attachment_id", func(t *testing.T) {

		readService := NewAttachmentReadService(
			nil,
			nil,
		)

		_, err := readService.Open(
			t.Context(),
			1,
			2,
			3,
			0,
		)

		if !errors.Is(err, domain.ErrInvalidAttachmentID) {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}
