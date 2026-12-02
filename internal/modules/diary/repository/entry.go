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

	// 1. Load authorization facts under the diary lock.

	authContext, err := loadLockedAuthorization(
		ctx,
		queries,
		entry.OwnerID,
		entry.DiaryID,
	)

	if err != nil {
		return nil, err
	}

	// 2. Apply centralized creation authorization.

	if err := authorizeEntryCreation(
		authContext,
	); err != nil {
		return nil, err
	}

	// 3. Encode geographical coordinates.

	latitude, longitude := encodeEntryLocation(
		entry.Location,
	)

	// 4. Encode custom metadata.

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

	// 5. Insert the entry.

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

	// 6. Retrieve the persisted entry.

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

	// 7. Commit before returning success.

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
