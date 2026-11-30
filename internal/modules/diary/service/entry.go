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

const (
	maxEntryTitleLength       = 100
	maxEntryDescriptionLength = 10000
	maxEntryMetadataPairs     = 50
	maxEntryMetadataKey       = 100
	maxEntryMetadataValue     = 1000
)

type EntryWriter interface {
	Create(
		ctx context.Context,
		entry *domain.DiaryEntry,
	) (*domain.DiaryEntry, error)
}

type CreateEntryInput struct {
	Title       string
	Description string
	OccurredAt  time.Time
	Location    *domain.Location
	KeyValues   map[string]string
	IsPrivate   *bool
}

type EntryService struct {
	entries EntryWriter
}

func NewEntryService(
	entries EntryWriter,
) *EntryService {
	return &EntryService{
		entries: entries,
	}
}

func (s *EntryService) Create(
	ctx context.Context,
	userID int64,
	diaryID int64,
	input CreateEntryInput,
) (*domain.DiaryEntry, error) {
	if userID <= 0 {
		return nil, domain.ErrInvalidOwner
	}

	if diaryID <= 0 {
		return nil, domain.ErrInvalidDiaryID
	}

	title := strings.TrimSpace(input.Title)

	if title == "" ||
		utf8.RuneCountInString(title) >
			maxEntryTitleLength {
		return nil, domain.ErrInvalidEntryTitle
	}

	if utf8.RuneCountInString(input.Description) >
		maxEntryDescriptionLength {
		return nil, domain.ErrInvalidEntryDescription
	}

	occurredAt := input.OccurredAt.UTC()

	if occurredAt.IsZero() ||
		occurredAt.Year() < 1000 ||
		occurredAt.Year() > 9999 {
		return nil, domain.ErrInvalidOccurredAt
	}

	if !validEntryLocation(input.Location) {
		return nil, domain.ErrInvalidLocation
	}

	if !validEntryMetadata(input.KeyValues) {
		return nil, domain.ErrInvalidKeyValues
	}

	isPrivate := true

	if input.IsPrivate != nil {
		isPrivate = *input.IsPrivate
	}

	// Copy metadata so the domain object does not
	// share a mutable map with the caller.
	keyValues := make(
		map[string]string,
		len(input.KeyValues),
	)

	for key, value := range input.KeyValues {
		keyValues[key] = value
	}

	var location *domain.Location

	if input.Location != nil {
		copyLocation := *input.Location
		location = &copyLocation
	}

	entry := &domain.DiaryEntry{
		DiaryID:     diaryID,
		OwnerID:     userID,
		Title:       title,
		Description: input.Description,
		OccurredAt:  occurredAt.Truncate(time.Microsecond),
		Location:    location,
		KeyValues:   keyValues,
		IsPrivate:   isPrivate,
		Version:     1,
		UpdatedBy:   userID,
	}

	created, err := s.entries.Create(ctx, entry)

	if err != nil {
		return nil, fmt.Errorf(
			"create diary entry: %w",
			err,
		)
	}

	return created, nil
}

func validEntryLocation(
	location *domain.Location,
) bool {
	if location == nil {
		return true
	}

	lat := location.Latitude
	lon := location.Longitude

	if math.IsNaN(lat) ||
		math.IsNaN(lon) ||
		math.IsInf(lat, 0) ||
		math.IsInf(lon, 0) {
		return false
	}

	return lat >= -90 &&
		lat <= 90 &&
		lon >= -180 &&
		lon <= 180
}

func validEntryMetadata(
	metadata map[string]string,
) bool {
	if len(metadata) > maxEntryMetadataPairs {
		return false
	}

	for key, value := range metadata {
		if strings.TrimSpace(key) == "" {
			return false
		}

		if utf8.RuneCountInString(key) >
			maxEntryMetadataKey {
			return false
		}

		if utf8.RuneCountInString(value) >
			maxEntryMetadataValue {
			return false
		}
	}

	return true
}
