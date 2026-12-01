package service

import (
	"context"
	"fmt"
	"math"

	"diary-api/internal/modules/diary/domain"
)

type EntryDeleter interface {
	Delete(
		ctx context.Context,
		userID int64,
		diaryID int64,
		entryID int64,
		expectedVersion int64,
	) error
}

type EntryDeleteService struct {
	entries EntryDeleter
}

func NewEntryDeleteService(
	entries EntryDeleter,
) *EntryDeleteService {
	return &EntryDeleteService{
		entries: entries,
	}
}

func (s *EntryDeleteService) Delete(
	ctx context.Context,
	userID int64,
	diaryID int64,
	entryID int64,
	expectedVersion int64,
) error {

	if userID <= 0 {
		return domain.ErrInvalidOwner
	}

	if diaryID <= 0 {
		return domain.ErrInvalidDiaryID
	}

	if entryID <= 0 {
		return domain.ErrInvalidEntryID
	}

	if expectedVersion <= 0 ||
		expectedVersion == math.MaxInt64 {

		return domain.ErrInvalidEntryDelete
	}

	err := s.entries.Delete(
		ctx,
		userID,
		diaryID,
		entryID,
		expectedVersion,
	)

	if err != nil {
		return fmt.Errorf(
			"delete diary entry: %w",
			err,
		)
	}

	return nil
}
