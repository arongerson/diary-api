package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"diary-api/internal/modules/media/domain"
	"diary-api/internal/modules/media/repository"
	"diary-api/internal/platform/storage"
)

type attachmentDeleterStub struct {
	attachment *domain.Attachment
	err        error
	called     bool
}

func (r *attachmentDeleterStub) Delete(
	_ context.Context,
	_ int64,
	_ int64,
	_ int64,
	_ int64,
) (*domain.Attachment, error) {

	r.called = true

	return r.attachment, r.err
}

// Embed the existing storage implementation and
// override only Delete to simulate a storage failure.
type failingDeleteStorage struct {
	storage.Storage
	err error
}

func (s *failingDeleteStorage) Delete(
	_ context.Context,
	_ string,
) error {

	return s.err
}

func TestAttachmentDeleteService(t *testing.T) {

	databaseErr := errors.New("database unavailable")

	tests := []struct {
		name        string
		repoErr     error
		storageErr  error
		wantErr     error
		wantRemoved bool
	}{
		{
			name:        "successful_deletion",
			wantRemoved: true,
		},
		{
			name:    "unauthorized_deletion",
			repoErr: domain.ErrAttachmentForbidden,
			wantErr: domain.ErrAttachmentForbidden,
		},
		{
			name:    "database_failure",
			repoErr: databaseErr,
			wantErr: databaseErr,
		},
		{
			name:    "uncertain_commit",
			repoErr: repository.ErrCommitUncertain,
			wantErr: repository.ErrCommitUncertain,
		},
		{
			name: "physical_deletion_failure",
			storageErr: errors.New(
				"filesystem unavailable",
			),
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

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

			_, err = store.Save(
				t.Context(),
				key,
				strings.NewReader("%PDF-1.7\nTest"),
				1024,
			)

			if err != nil {
				t.Fatal(err)
			}

			repo := &attachmentDeleterStub{
				attachment: &domain.Attachment{
					ID:         10,
					EntryID:    3,
					StorageKey: key,
				},
				err: tt.repoErr,
			}

			var deleteStore storage.Storage = store

			if tt.storageErr != nil {

				deleteStore = &failingDeleteStorage{
					Storage: store,
					err:     tt.storageErr,
				}
			}

			deleteService := NewAttachmentDeleteService(
				repo,
				deleteStore,
			)

			err = deleteService.Delete(
				t.Context(),
				1,
				2,
				3,
				10,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected error %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if !repo.called {
				t.Fatal("repository was not called")
			}

			file, err := store.Open(
				t.Context(),
				key,
			)

			if tt.wantRemoved {

				if file != nil {
					_ = file.Close()
				}

				if !errors.Is(
					err,
					storage.ErrObjectNotFound,
				) {
					t.Fatalf(
						"expected removed file, got %v",
						err,
					)
				}

				return
			}

			if err != nil {
				t.Fatalf(
					"expected preserved file: %v",
					err,
				)
			}

			defer file.Close()
		})
	}
}
