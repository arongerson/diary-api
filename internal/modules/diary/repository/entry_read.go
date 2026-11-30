package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/repository/diarydb"
)

func (r *EntryRepository) FindByID(
	ctx context.Context,
	userID int64,
	diaryID int64,
	entryID int64,
) (*domain.DiaryEntry, error) {
	row, err := r.queries.GetAccessibleDiaryEntry(
		ctx,
		diarydb.GetAccessibleDiaryEntryParams{
			UserID:  userID,
			DiaryID: diaryID,
			EntryID: entryID,
		},
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrEntryNotFound
	}

	if err != nil {
		return nil, fmt.Errorf(
			"retrieve accessible entry: %w",
			err,
		)
	}

	entry, err := toDomainEntry(row)

	if err != nil {
		return nil, fmt.Errorf(
			"map accessible entry: %w",
			err,
		)
	}

	return entry, nil
}

func (r *EntryRepository) List(
	ctx context.Context,
	userID int64,
	diaryID int64,
	filter domain.EntryFilter,
) ([]*domain.DiaryEntry, int64, error) {
	tx, err := r.db.BeginTx(
		ctx,
		&sql.TxOptions{
			Isolation: sql.LevelRepeatableRead,
			ReadOnly:  true,
		},
	)

	if err != nil {
		return nil, 0, fmt.Errorf(
			"begin entry read transaction: %w",
			err,
		)
	}

	defer tx.Rollback()

	queries := r.queries.WithTx(tx)

	_, err = queries.GetAccessibleDiaryForEntries(
		ctx,
		diarydb.GetAccessibleDiaryForEntriesParams{
			UserID:  userID,
			DiaryID: diaryID,
		},
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, domain.ErrDiaryNotFound
	}

	if err != nil {
		return nil, 0, fmt.Errorf(
			"verify diary accessibility: %w",
			err,
		)
	}

	fromDate, toDate := entryDateBounds(filter)

	total, err := queries.CountAccessibleDiaryEntries(
		ctx,
		diarydb.CountAccessibleDiaryEntriesParams{
			DiaryID:  diaryID,
			UserID:   userID,
			FromDate: fromDate,
			ToDate:   toDate,
		},
	)

	if err != nil {
		return nil, 0, fmt.Errorf(
			"count accessible entries: %w",
			err,
		)
	}

	offset := (filter.Page - 1) * filter.Size

	rows, err := queries.ListAccessibleDiaryEntries(
		ctx,
		diarydb.ListAccessibleDiaryEntriesParams{
			DiaryID:  diaryID,
			UserID:   userID,
			FromDate: fromDate,
			ToDate:   toDate,
			Limit:    filter.Size,
			Offset:   offset,
		},
	)

	if err != nil {
		return nil, 0, fmt.Errorf(
			"list accessible entries: %w",
			err,
		)
	}

	entries := make(
		[]*domain.DiaryEntry,
		0,
		len(rows),
	)

	for _, row := range rows {
		entry, err := toDomainEntry(row)

		if err != nil {
			return nil, 0, fmt.Errorf(
				"map diary entry %d: %w",
				row.ID,
				err,
			)
		}

		entries = append(entries, entry)
	}

	if err := tx.Commit(); err != nil {
		return nil, 0, fmt.Errorf(
			"commit entry read transaction: %w",
			err,
		)
	}

	return entries, total, nil
}

func entryDateBounds(
	filter domain.EntryFilter,
) (time.Time, time.Time) {
	fromDate := time.Date(
		1000, 1, 1,
		0, 0, 0, 0,
		time.UTC,
	)

	toDate := time.Date(
		9999, 12, 31,
		23, 59, 59, 999999000,
		time.UTC,
	)

	if filter.From != nil {
		fromDate = filter.From.UTC()
	}

	if filter.To != nil {
		toDate = filter.To.UTC().
			Add(-time.Microsecond)
	}

	return fromDate, toDate
}
