package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"

	"diary-api/internal/modules/diary/authorization"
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

	// 1. Lock diary, permission and entry records.

	authContext, row, err :=
		loadLockedEntryAuthorization(
			ctx,
			queries,
			userID,
			diaryID,
			entryID,
		)

	if err != nil {
		return nil, err
	}

	// 2. Apply centralized update authorization.

	if err := authorizeEntryMutation(
		authorization.UpdateEntry,
		authContext,
	); err != nil {

		return nil, err
	}

	// 3. Only the entry owner may change its privacy.

	if input.IsPrivate != nil &&
		*input.IsPrivate != row.IsPrivate &&
		row.OwnerID != userID {

		return nil, domain.ErrEntryUpdateForbidden
	}

	// 4. Verify the expected version.

	if row.Version != input.Version {
		return nil, domain.ErrEntryVersionConflict
	}

	// 5. Start with existing database values.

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

	// 6. Replace only fields provided by the client.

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
		encoded, err := json.Marshal(
			*input.KeyValues,
		)

		if err != nil {
			return nil, fmt.Errorf(
				"encode entry metadata: %w",
				err,
			)
		}

		params.KeyValues = encoded
	}

	// 7. Execute the version-controlled update.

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

	// 8. Retrieve the updated database record.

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

	// 9. Commit before returning success.

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf(
			"commit entry update: %w",
			err,
		)
	}

	return entry, nil
}
