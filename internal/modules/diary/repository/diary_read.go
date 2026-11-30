package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/repository/diarydb"
)

func (r *DiaryRepository) FindAccessibleByID(
	ctx context.Context,
	userID int64,
	diaryID int64,
) (*domain.Diary, error) {
	row, err := r.queries.GetAccessibleDiaryByID(
		ctx,
		diarydb.GetAccessibleDiaryByIDParams{
			DiaryID: diaryID,
			UserID:  userID,
		},
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrDiaryNotFound
	}

	if err != nil {
		return nil, fmt.Errorf(
			"retrieve accessible diary: %w", err,
		)
	}

	return toDomainDiary(row), nil
}

func (r *DiaryRepository) ListAccessible(
	ctx context.Context,
	userID int64,
	limit int32,
	offset int32,
) ([]*domain.Diary, error) {
	rows, err := r.queries.ListAccessibleDiaries(
		ctx,
		diarydb.ListAccessibleDiariesParams{
			UserID: userID,
			Limit:  limit,
			Offset: offset,
		},
	)

	if err != nil {
		return nil, fmt.Errorf(
			"list accessible diaries: %w", err,
		)
	}

	diaries := make(
		[]*domain.Diary,
		0,
		len(rows),
	)

	for _, row := range rows {
		diaries = append(
			diaries,
			toDomainDiary(row),
		)
	}

	return diaries, nil
}
