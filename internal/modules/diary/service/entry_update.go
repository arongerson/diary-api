package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"diary-api/internal/modules/diary/domain"
)

type EntryUpdater interface {
	Update(
		ctx context.Context,
		userID int64,
		diaryID int64,
		entryID int64,
		input domain.UpdateEntryInput,
	) (*domain.DiaryEntry, error)
}

type EntryUpdateService struct {
	entries EntryUpdater
}

func NewEntryUpdateService(
	entries EntryUpdater,
) *EntryUpdateService {
	return &EntryUpdateService{
		entries: entries,
	}
}

func (s *EntryUpdateService) Update(
	ctx context.Context,
	userID int64,
	diaryID int64,
	entryID int64,
	input domain.UpdateEntryInput,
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

	if input.Version <= 0 ||
		input.Version == math.MaxInt64 ||
		!input.HasChanges() {

		return nil, domain.ErrInvalidEntryUpdate
	}

	if input.Title != nil {
		title := strings.TrimSpace(*input.Title)

		if title == "" ||
			!utf8.ValidString(title) ||
			utf8.RuneCountInString(title) > 100 {

			return nil, domain.ErrInvalidEntryUpdate
		}

		input.Title = &title
	}

	if input.Description != nil {
		description := *input.Description

		if !utf8.ValidString(description) ||
			utf8.RuneCountInString(description) > 10000 {

			return nil, domain.ErrInvalidEntryUpdate
		}
	}

	if input.OccurredAt != nil {
		occurredAt := input.OccurredAt.UTC()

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

		if occurredAt.Before(minDate) ||
			occurredAt.After(maxDate) ||
			occurredAt.Nanosecond()%1000 != 0 {

			return nil, domain.ErrInvalidEntryUpdate
		}

		input.OccurredAt = &occurredAt
	}

	if !input.LocationProvided &&
		input.Location != nil {

		return nil, domain.ErrInvalidEntryUpdate
	}

	if input.LocationProvided &&
		input.Location != nil {

		lat := input.Location.Latitude
		lon := input.Location.Longitude

		if math.IsNaN(lat) ||
			math.IsNaN(lon) ||
			math.IsInf(lat, 0) ||
			math.IsInf(lon, 0) ||
			lat < -90 ||
			lat > 90 ||
			lon < -180 ||
			lon > 180 {

			return nil, domain.ErrInvalidEntryUpdate
		}
	}

	if input.KeyValues != nil {
		metadata := *input.KeyValues

		if metadata == nil || len(metadata) > 50 {
			return nil, domain.ErrInvalidEntryUpdate
		}

		for key, value := range metadata {
			if strings.TrimSpace(key) == "" ||
				!utf8.ValidString(key) ||
				!utf8.ValidString(value) ||
				utf8.RuneCountInString(key) > 100 ||
				utf8.RuneCountInString(value) > 1000 {

				return nil, domain.ErrInvalidEntryUpdate
			}
		}
	}

	entry, err := s.entries.Update(
		ctx,
		userID,
		diaryID,
		entryID,
		input,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"update diary entry: %w",
			err,
		)
	}

	return entry, nil
}
