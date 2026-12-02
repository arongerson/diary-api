package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"diary-api/internal/modules/diary/authorization"
	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/repository/diarydb"
)

type DiaryRepository struct {
	db      *sql.DB
	queries *diarydb.Queries
}

func NewDiaryRepository(db *sql.DB) *DiaryRepository {
	return &DiaryRepository{
		db:      db,
		queries: diarydb.New(db),
	}
}

func (r *DiaryRepository) Create(
	ctx context.Context,
	diary *domain.Diary,
) (*domain.Diary, error) {
	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return nil, fmt.Errorf(
			"begin diary transaction: %w", err,
		)
	}

	defer tx.Rollback()

	queries := r.queries.WithTx(tx)

	var description sql.NullString

	if diary.Description != nil {
		description = sql.NullString{
			String: *diary.Description,
			Valid:  true,
		}
	}

	id, err := queries.CreateDiary(
		ctx,
		diarydb.CreateDiaryParams{
			Name:        diary.Name,
			Description: description,
			OwnerID:     diary.OwnerID,
			IsPrivate:   diary.IsPrivate,
		},
	)

	if err != nil {
		return nil, fmt.Errorf(
			"insert diary: %w", err,
		)
	}

	row, err := queries.GetOwnedDiaryByID(
		ctx,
		diarydb.GetOwnedDiaryByIDParams{
			ID:      id,
			OwnerID: diary.OwnerID,
		},
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrDiaryNotFound
	}

	if err != nil {
		return nil, fmt.Errorf(
			"retrieve created diary: %w", err,
		)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf(
			"commit diary creation: %w", err,
		)
	}

	created := toDomainDiary(row)

	created.EffectivePermission =
		authorization.PermissionOwner

	return created, nil
}

func toDomainDiary(row diarydb.Diary) *domain.Diary {
	return &domain.Diary{
		ID:          row.ID,
		Name:        row.Name,
		Description: nullableString(row.Description),
		OwnerID:     row.OwnerID,
		IsPrivate:   row.IsPrivate,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
		DeletedAt:   nullableTime(row.DeletedAt),
	}
}

func nullableString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}

	return &value.String
}

func nullableTime(value sql.NullTime) *time.Time {
	if !value.Valid {
		return nil
	}

	return &value.Time
}
