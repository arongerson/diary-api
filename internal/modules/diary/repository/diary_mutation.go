package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"diary-api/internal/modules/diary/authorization"
	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/repository/diarydb"
)

func (r *DiaryRepository) UpdateOwned(
	ctx context.Context,
	userID int64,
	diaryID int64,
	update domain.DiaryUpdate,
) (*domain.Diary, error) {
	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return nil, fmt.Errorf(
			"begin diary update transaction: %w",
			err,
		)
	}

	defer tx.Rollback()

	queries := r.queries.WithTx(tx)

	current, err := queries.GetOwnedDiaryForUpdate(
		ctx,
		diarydb.GetOwnedDiaryForUpdateParams{
			ID:      diaryID,
			OwnerID: userID,
		},
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrDiaryNotFound
	}

	if err != nil {
		return nil, fmt.Errorf(
			"lock diary for update: %w",
			err,
		)
	}

	if update.Name != nil {
		current.Name = *update.Name
	}

	if update.DescriptionPresent {
		current.Description = sql.NullString{}

		if update.Description != nil {
			current.Description = sql.NullString{
				String: *update.Description,
				Valid:  true,
			}
		}
	}

	if update.IsPrivate != nil {
		current.IsPrivate = *update.IsPrivate
	}

	err = queries.UpdateOwnedDiary(
		ctx,
		diarydb.UpdateOwnedDiaryParams{
			ID:          diaryID,
			OwnerID:     userID,
			Name:        current.Name,
			Description: current.Description,
			IsPrivate:   current.IsPrivate,
		},
	)

	if err != nil {
		return nil, fmt.Errorf(
			"update owned diary: %w",
			err,
		)
	}

	updated, err := queries.GetOwnedDiaryByID(
		ctx,
		diarydb.GetOwnedDiaryByIDParams{
			ID:      diaryID,
			OwnerID: userID,
		},
	)

	if err != nil {
		return nil, fmt.Errorf(
			"retrieve updated diary: %w",
			err,
		)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf(
			"commit diary update: %w",
			err,
		)
	}

	diary := toDomainDiary(updated)

	diary.EffectivePermission =
		authorization.PermissionOwner

	return diary, nil
}

func (r *DiaryRepository) SoftDeleteOwned(
	ctx context.Context,
	userID int64,
	diaryID int64,
) error {
	affected, err := r.queries.SoftDeleteOwnedDiary(
		ctx,
		diarydb.SoftDeleteOwnedDiaryParams{
			ID:      diaryID,
			OwnerID: userID,
		},
	)

	if err != nil {
		return fmt.Errorf(
			"soft-delete owned diary: %w",
			err,
		)
	}

	if affected == 0 {
		return domain.ErrDiaryNotFound
	}

	return nil
}
