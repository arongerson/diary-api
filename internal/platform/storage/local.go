package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
)

type LocalStorage struct {
	root    string
	scanner Scanner
}

var _ Storage = (*LocalStorage)(nil)

func NewLocalStorage(
	root string,
) (*LocalStorage, error) {

	if strings.TrimSpace(root) == "" {
		return nil, errors.New(
			"storage root is required",
		)
	}

	absoluteRoot, err := filepath.Abs(root)

	if err != nil {
		return nil, fmt.Errorf(
			"resolve storage root: %w",
			err,
		)
	}

	if err := os.MkdirAll(
		absoluteRoot,
		0700,
	); err != nil {
		return nil, fmt.Errorf(
			"create storage root: %w",
			err,
		)
	}

	return &LocalStorage{
		root: absoluteRoot,
	}, nil
}

func (s *LocalStorage) objectPath(
	key string,
) (string, error) {

	if err := ValidateKey(key); err != nil {
		return "", err
	}

	return filepath.Join(s.root, key), nil
}

func (s *LocalStorage) Save(
	ctx context.Context,
	key string,
	source io.Reader,
	maxBytes int64,
) (ObjectInfo, error) {

	if err := ctx.Err(); err != nil {
		return ObjectInfo{}, err
	}

	if maxBytes <= 0 || maxBytes == math.MaxInt64 {
		return ObjectInfo{}, ErrInvalidSizeLimit
	}

	if source == nil {
		return ObjectInfo{}, ErrEmptyObject
	}

	target, err := s.objectPath(key)

	if err != nil {
		return ObjectInfo{}, err
	}

	tempFile, err := os.CreateTemp(
		s.root,
		".upload-*",
	)

	if err != nil {
		return ObjectInfo{}, fmt.Errorf(
			"create temporary file: %w",
			err,
		)
	}

	tempPath := tempFile.Name()

	defer func() {
		_ = tempFile.Close()
		_ = os.Remove(tempPath)
	}()

	reader := &contextReader{
		ctx:    ctx,
		source: source,
	}

	limitedReader := io.LimitReader(
		reader,
		maxBytes+1,
	)

	written, err := io.Copy(
		tempFile,
		limitedReader,
	)

	if err != nil {
		return ObjectInfo{}, fmt.Errorf(
			"write storage object: %w",
			err,
		)
	}

	if written > maxBytes {
		return ObjectInfo{}, ErrSizeLimitExceeded
	}

	if written == 0 {
		return ObjectInfo{}, ErrEmptyObject
	}

	if err := ctx.Err(); err != nil {
		return ObjectInfo{}, err
	}

	if err := tempFile.Close(); err != nil {
		return ObjectInfo{}, fmt.Errorf(
			"close storage object: %w",
			err,
		)
	}

	if s.scanner != nil {
		if err := s.scanner.Scan(ctx, tempPath); err != nil {
			return ObjectInfo{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return ObjectInfo{}, err
	}

	// Publish the completed file without overwriting
	// an existing object.
	if err := os.Link(tempPath, target); err != nil {

		if errors.Is(err, os.ErrExist) {
			return ObjectInfo{}, ErrObjectAlreadyExists
		}

		return ObjectInfo{}, fmt.Errorf(
			"publish storage object: %w",
			err,
		)
	}

	return ObjectInfo{
		Key:       key,
		SizeBytes: written,
	}, nil
}

func (s *LocalStorage) Open(
	ctx context.Context,
	key string,
) (io.ReadSeekCloser, error) {

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	path, err := s.objectPath(key)

	if err != nil {
		return nil, err
	}

	file, err := os.Open(path)

	if err != nil {

		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrObjectNotFound
		}

		return nil, fmt.Errorf(
			"open storage object: %w",
			err,
		)
	}

	return file, nil
}

func (s *LocalStorage) Delete(
	ctx context.Context,
	key string,
) error {

	if err := ctx.Err(); err != nil {
		return err
	}

	path, err := s.objectPath(key)

	if err != nil {
		return err
	}

	err = os.Remove(path)

	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf(
			"delete storage object: %w",
			err,
		)
	}

	return nil
}

type contextReader struct {
	ctx    context.Context
	source io.Reader
}

func (r *contextReader) Read(
	buffer []byte,
) (int, error) {

	if err := r.ctx.Err(); err != nil {
		return 0, err
	}

	return r.source.Read(buffer)
}
