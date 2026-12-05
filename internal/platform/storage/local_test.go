package storage

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

func newTestLocalStorage(
	t *testing.T,
) *LocalStorage {

	t.Helper()

	store, err := NewLocalStorage(t.TempDir())

	if err != nil {
		t.Fatal(err)
	}

	return store
}

func newTestStorageKey(t *testing.T) string {

	t.Helper()

	key, err := GenerateKey()

	if err != nil {
		t.Fatal(err)
	}

	return key
}

func TestLocalStorageLifecycle(t *testing.T) {

	store := newTestLocalStorage(t)
	key := newTestStorageKey(t)

	ctx := t.Context()

	content := "Example attachment content"

	info, err := store.Save(
		ctx,
		key,
		strings.NewReader(content),
		1024,
	)

	if err != nil {
		t.Fatal(err)
	}

	if info.Key != key {
		t.Errorf("unexpected storage key: %q", info.Key)
	}

	if info.SizeBytes != int64(len(content)) {
		t.Errorf(
			"unexpected stored size: %d",
			info.SizeBytes,
		)
	}

	file, err := store.Open(ctx, key)

	if err != nil {
		t.Fatal(err)
	}

	actual, err := io.ReadAll(file)

	if err != nil {
		_ = file.Close()
		t.Fatal(err)
	}

	if string(actual) != content {
		t.Errorf("unexpected content: %q", actual)
	}

	// Verify seeking for future HTTP Range support.
	if _, err := file.Seek(8, io.SeekStart); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}

	remaining, err := io.ReadAll(file)

	_ = file.Close()

	if err != nil {
		t.Fatal(err)
	}

	if string(remaining) != content[8:] {
		t.Error("unexpected content after seek")
	}

	if err := store.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}

	_, err = store.Open(ctx, key)

	if !errors.Is(err, ErrObjectNotFound) {
		t.Fatalf("unexpected error: %v", err)
	}

	// Deleting an already missing file is successful.
	if err := store.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
}

func TestLocalStorageSizeLimit(t *testing.T) {

	store := newTestLocalStorage(t)

	key := newTestStorageKey(t)

	_, err := store.Save(
		t.Context(),
		key,
		strings.NewReader("123456"),
		5,
	)

	if !errors.Is(err, ErrSizeLimitExceeded) {
		t.Fatalf("unexpected error: %v", err)
	}

	// Neither the completed file nor temporary
	// upload files should remain.
	files, err := os.ReadDir(store.root)

	if err != nil {
		t.Fatal(err)
	}

	if len(files) != 0 {
		t.Errorf(
			"expected empty storage, got %d files",
			len(files),
		)
	}
}

func TestLocalStoragePreventsOverwrite(t *testing.T) {

	store := newTestLocalStorage(t)
	key := newTestStorageKey(t)

	ctx := t.Context()

	_, err := store.Save(
		ctx,
		key,
		strings.NewReader("original"),
		1024,
	)

	if err != nil {
		t.Fatal(err)
	}

	_, err = store.Save(
		ctx,
		key,
		strings.NewReader("replacement"),
		1024,
	)

	if !errors.Is(err, ErrObjectAlreadyExists) {
		t.Fatalf("unexpected error: %v", err)
	}

	file, err := store.Open(ctx, key)

	if err != nil {
		t.Fatal(err)
	}

	defer file.Close()

	content, err := io.ReadAll(file)

	if err != nil {
		t.Fatal(err)
	}

	if string(content) != "original" {
		t.Errorf(
			"original file was overwritten: %q",
			content,
		)
	}
}

func TestLocalStorageRejectsInvalidKey(t *testing.T) {

	store := newTestLocalStorage(t)

	_, err := store.Save(
		t.Context(),
		"../../outside.pdf",
		strings.NewReader("content"),
		1024,
	)

	if !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLocalStorageRejectsEmptyFile(t *testing.T) {

	store := newTestLocalStorage(t)

	_, err := store.Save(
		t.Context(),
		newTestStorageKey(t),
		strings.NewReader(""),
		1024,
	)

	if !errors.Is(err, ErrEmptyObject) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLocalStorageCancelledContext(t *testing.T) {

	store := newTestLocalStorage(t)

	ctx, cancel := context.WithCancel(t.Context())

	cancel()

	_, err := store.Save(
		ctx,
		newTestStorageKey(t),
		strings.NewReader("content"),
		1024,
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error: %v", err)
	}
}
