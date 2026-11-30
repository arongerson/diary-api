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

func (r *EntryRepository) Update(
	ctx context.Context,
	userID int64,
	diaryID int64,
	entryID int64,
	input domain.UpdateEntryInput,
) (*domain.DiaryEntry, error) {

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return nil, fmt.Errorf(
			"begin entry update transaction: %w",
			err,
		)
	}

	defer tx.Rollback()

	queries := r.queries.WithTx(tx)

	// 1. Lock the parent diary.

	diary, err := queries.LockDiaryForEntryUpdate(
		ctx,
		diaryID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrEntryNotFound
	}

	if err != nil {
		return nil, fmt.Errorf(
			"lock parent diary: %w",
			err,
		)
	}

	canWrite := diary.OwnerID == userID

	// 2. Check collaborator permissions.

	if diary.OwnerID != userID {
		if diary.IsPrivate {
			return nil, domain.ErrEntryNotFound
		}

		access, err :=
			queries.LockDiaryAccessForEntryUpdate(
				ctx,
				diarydb.LockDiaryAccessForEntryUpdateParams{
					DiaryID: diaryID,
					UserID:  userID,
				},
			)

		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrEntryNotFound
		}

		if err != nil {
			return nil, fmt.Errorf(
				"lock diary access: %w",
				err,
			)
		}

		switch string(access.Permission) {
		case "READ":
			canWrite = false

		case "READ_WRITE":
			canWrite = true

		default:
			return nil, domain.ErrEntryNotFound
		}
	}

	// 3. Lock the entry.

	row, err := queries.LockEntryForUpdate(
		ctx,
		diarydb.LockEntryForUpdateParams{
			EntryID: entryID,
			DiaryID: diaryID,
		},
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrEntryNotFound
	}

	if err != nil {
		return nil, fmt.Errorf(
			"lock diary entry: %w",
			err,
		)
	}

	// 4. Check entry visibility before write permission.

	if row.IsPrivate && row.OwnerID != userID {
		return nil, domain.ErrEntryNotFound
	}

	if !canWrite {
		return nil, domain.ErrEntryUpdateForbidden
	}

	// Only the entry owner may change its privacy.

	if input.IsPrivate != nil &&
		*input.IsPrivate != row.IsPrivate &&
		row.OwnerID != userID {

		return nil, domain.ErrEntryUpdateForbidden
	}

	// 5. Verify the expected version.

	if row.Version != input.Version {
		return nil, domain.ErrEntryVersionConflict
	}

	// 6. Start with existing database values.

	params := diarydb.UpdateDiaryEntryParams{
		Title:           row.Title,
		Description:     row.Description,
		OccurredAt:      row.OccurredAt,
		Latitude:        row.Latitude,
		Longitude:       row.Longitude,
		KeyValues:       row.KeyValues,
		IsPrivate:       row.IsPrivate,
		UpdatedBy:       userID,
		EntryID:         entryID,
		DiaryID:         diaryID,
		ExpectedVersion: input.Version,
	}

	// 7. Replace only fields provided by the client.

	if input.Title != nil {
		params.Title = *input.Title
	}

	if input.Description != nil {
		params.Description = *input.Description
	}

	if input.OccurredAt != nil {
		params.OccurredAt = input.OccurredAt.UTC()
	}

	if input.IsPrivate != nil {
		params.IsPrivate = *input.IsPrivate
	}

	if input.LocationProvided {
		params.Latitude = sql.NullString{}
		params.Longitude = sql.NullString{}

		if input.Location != nil {
			params.Latitude = sql.NullString{
				String: strconv.FormatFloat(
					input.Location.Latitude,
					'f',
					6,
					64,
				),
				Valid: true,
			}

			params.Longitude = sql.NullString{
				String: strconv.FormatFloat(
					input.Location.Longitude,
					'f',
					6,
					64,
				),
				Valid: true,
			}
		}
	}

	if input.KeyValues != nil {
		encoded, err := json.Marshal(*input.KeyValues)

		if err != nil {
			return nil, fmt.Errorf(
				"encode entry metadata: %w",
				err,
			)
		}

		params.KeyValues = encoded
	}

	// 8. Execute the version-controlled update.

	affected, err := queries.UpdateDiaryEntry(
		ctx,
		params,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"update diary entry: %w",
			err,
		)
	}

	if affected != 1 {
		return nil, domain.ErrEntryVersionConflict
	}

	// 9. Retrieve the updated database record.

	updated, err := queries.LockEntryForUpdate(
		ctx,
		diarydb.LockEntryForUpdateParams{
			EntryID: entryID,
			DiaryID: diaryID,
		},
	)

	if err != nil {
		return nil, fmt.Errorf(
			"retrieve updated entry: %w",
			err,
		)
	}

	entry, err := toDomainEntry(updated)

	if err != nil {
		return nil, fmt.Errorf(
			"map updated entry: %w",
			err,
		)
	}

	// 10. Commit before returning success.

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf(
			"commit entry update: %w",
			err,
		)
	}

	return entry, nil
}
