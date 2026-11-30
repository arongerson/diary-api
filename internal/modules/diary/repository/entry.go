package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/repository/diarydb"
)

type EntryRepository struct {
	db      *sql.DB
	queries *diarydb.Queries
}

func NewEntryRepository(db *sql.DB) *EntryRepository {
	return &EntryRepository{
		db:      db,
		queries: diarydb.New(db),
	}
}

func (r *EntryRepository) Create(
	ctx context.Context,
	entry *domain.DiaryEntry,
) (*domain.DiaryEntry, error) {
	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return nil, fmt.Errorf(
			"begin entry creation transaction: %w",
			err,
		)
	}

	defer tx.Rollback()

	queries := r.queries.WithTx(tx)

	// Lock the parent diary first.
	diary, err := queries.GetDiaryForEntryCreation(
		ctx,
		entry.DiaryID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrDiaryNotFound
	}

	if err != nil {
		return nil, fmt.Errorf(
			"lock parent diary: %w",
			err,
		)
	}

	// The diary owner has write access.
	// Other users require explicit READ_WRITE access.
	if diary.OwnerID != entry.OwnerID {
		if diary.IsPrivate {
			return nil, domain.ErrDiaryNotFound
		}

		access, err := queries.GetDiaryAccessForEntryCreation(
			ctx,
			diarydb.GetDiaryAccessForEntryCreationParams{
				DiaryID: entry.DiaryID,
				UserID:  entry.OwnerID,
			},
		)

		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrDiaryNotFound
		}

		if err != nil {
			return nil, fmt.Errorf(
				"retrieve diary write permission: %w",
				err,
			)
		}

		if string(access.Permission) != "READ_WRITE" {
			return nil, domain.ErrDiaryNotFound
		}
	}

	latitude, longitude := encodeEntryLocation(
		entry.Location,
	)

	metadata := entry.KeyValues

	if metadata == nil {
		metadata = map[string]string{}
	}

	keyValues, err := json.Marshal(metadata)

	if err != nil {
		return nil, fmt.Errorf(
			"encode entry metadata: %w",
			err,
		)
	}

	entryID, err := queries.CreateDiaryEntry(
		ctx,
		diarydb.CreateDiaryEntryParams{
			DiaryID:     entry.DiaryID,
			OwnerID:     entry.OwnerID,
			Title:       entry.Title,
			Description: entry.Description,
			OccurredAt:  entry.OccurredAt.UTC(),
			Latitude:    latitude,
			Longitude:   longitude,
			KeyValues:   keyValues,
			IsPrivate:   entry.IsPrivate,
			UpdatedBy:   entry.OwnerID,
		},
	)

	if err != nil {
		return nil, fmt.Errorf(
			"insert diary entry: %w",
			err,
		)
	}

	row, err := queries.GetCreatedDiaryEntry(
		ctx,
		entryID,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"retrieve created entry: %w",
			err,
		)
	}

	created, err := toDomainEntry(row)

	if err != nil {
		return nil, fmt.Errorf(
			"map created entry: %w",
			err,
		)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf(
			"commit entry creation: %w",
			err,
		)
	}

	return created, nil
}

func encodeEntryLocation(
	location *domain.Location,
) (sql.NullString, sql.NullString) {
	if location == nil {
		return sql.NullString{}, sql.NullString{}
	}

	latitude := sql.NullString{
		String: strconv.FormatFloat(
			location.Latitude,
			'f',
			6,
			64,
		),
		Valid: true,
	}

	longitude := sql.NullString{
		String: strconv.FormatFloat(
			location.Longitude,
			'f',
			6,
			64,
		),
		Valid: true,
	}

	return latitude, longitude
}

func toDomainEntry(
	row diarydb.DiaryEntry,
) (*domain.DiaryEntry, error) {
	var location *domain.Location

	if row.Latitude.Valid != row.Longitude.Valid {
		return nil, errors.New(
			"inconsistent stored entry coordinates",
		)
	}

	if row.Latitude.Valid {
		latitude, err := strconv.ParseFloat(
			row.Latitude.String,
			64,
		)

		if err != nil {
			return nil, fmt.Errorf(
				"parse stored latitude: %w",
				err,
			)
		}

		longitude, err := strconv.ParseFloat(
			row.Longitude.String,
			64,
		)

		if err != nil {
			return nil, fmt.Errorf(
				"parse stored longitude: %w",
				err,
			)
		}

		location = &domain.Location{
			Latitude:  latitude,
			Longitude: longitude,
		}
	}

	keyValues := make(map[string]string)

	if err := json.Unmarshal(
		row.KeyValues,
		&keyValues,
	); err != nil {
		return nil, fmt.Errorf(
			"decode stored metadata: %w",
			err,
		)
	}

	if keyValues == nil {
		keyValues = map[string]string{}
	}

	return &domain.DiaryEntry{
		ID:          row.ID,
		DiaryID:     row.DiaryID,
		OwnerID:     row.OwnerID,
		Title:       row.Title,
		Description: row.Description,
		OccurredAt:  row.OccurredAt.UTC(),
		Location:    location,
		KeyValues:   keyValues,
		IsPrivate:   row.IsPrivate,
		Version:     row.Version,
		UpdatedBy:   row.UpdatedBy,
		CreatedAt:   row.CreatedAt.UTC(),
		UpdatedAt:   row.UpdatedAt.UTC(),
	}, nil
}
