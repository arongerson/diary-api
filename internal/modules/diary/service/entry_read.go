package service

import (
	"context"
	"fmt"
	"time"

	"diary-api/internal/modules/diary/domain"
)

const (
	DefaultEntryPageSize int32 = 20
	MaxEntryPageSize     int32 = 100
	MaxEntryPage         int32 = 100000
)

type EntryReader interface {
	FindByID(
		ctx context.Context,
		userID int64,
		diaryID int64,
		entryID int64,
	) (*domain.DiaryEntry, error)

	List(
		ctx context.Context,
		userID int64,
		diaryID int64,
		filter domain.EntryFilter,
	) ([]*domain.DiaryEntry, int64, error)
}

type EntryReadService struct {
	entries EntryReader
}

func NewEntryReadService(
	entries EntryReader,
) *EntryReadService {
	return &EntryReadService{
		entries: entries,
	}
}

func (s *EntryReadService) GetByID(
	ctx context.Context,
	userID int64,
	diaryID int64,
	entryID int64,
) (*domain.DiaryEntry, error) {
	if userID <= 0 {
		return nil, domain.ErrInvalidOwner
	}

	if diaryID <= 0 {
		return nil, domain.ErrInvalidDiaryID
	}

	if entryID <= 0 {
		return nil, domain.ErrInvalidEntryID
	}

	entry, err := s.entries.FindByID(
		ctx,
		userID,
		diaryID,
		entryID,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"get diary entry: %w",
			err,
		)
	}

	return entry, nil
}

func (s *EntryReadService) List(
	ctx context.Context,
	userID int64,
	diaryID int64,
	filter domain.EntryFilter,
) (*domain.EntryPage, error) {
	if userID <= 0 {
		return nil, domain.ErrInvalidOwner
	}

	if diaryID <= 0 {
		return nil, domain.ErrInvalidDiaryID
	}

	if filter.Page < 1 ||
		filter.Page > MaxEntryPage ||
		filter.Size < 1 ||
		filter.Size > MaxEntryPageSize {
		return nil, domain.ErrInvalidEntryPagination
	}

	if !validEntryDateRange(filter) {
		return nil, domain.ErrInvalidEntryDateRange
	}

	entries, total, err := s.entries.List(
		ctx,
		userID,
		diaryID,
		filter,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"list diary entries: %w",
			err,
		)
	}

	if entries == nil {
		entries = []*domain.DiaryEntry{}
	}

	totalPages := total / int64(filter.Size)

	if total%int64(filter.Size) != 0 {
		totalPages++
	}

	return &domain.EntryPage{
		Items:      entries,
		Page:       filter.Page,
		Size:       filter.Size,
		TotalItems: total,
		TotalPages: totalPages,
		HasNext:    int64(filter.Page) < totalPages,
	}, nil
}

func validEntryDateRange(
	filter domain.EntryFilter,
) bool {
	minDate := time.Date(
		1000, 1, 1,
		0, 0, 0, 0,
		time.UTC,
	)

	maxDate := time.Date(
		9999, 12, 31,
		23, 59, 59, 999999000,
		time.UTC,
	)

	if filter.From != nil {
		from := filter.From.UTC()

		if from.Before(minDate) ||
			from.After(maxDate) ||
			from.Nanosecond()%1000 != 0 {
			return false
		}
	}

	if filter.To != nil {
		to := filter.To.UTC()

		if !to.After(minDate) ||
			to.After(maxDate) ||
			to.Nanosecond()%1000 != 0 {
			return false
		}
	}

	if filter.From != nil && filter.To != nil {
		if !filter.From.Before(*filter.To) {
			return false
		}
	}

	return true
}
