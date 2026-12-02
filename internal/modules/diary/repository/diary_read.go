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
			"retrieve accessible diary: %w",
			err,
		)
	}

	permission, err := decodeEffectivePermission(
		row.EffectivePermission,
	)

	if err != nil {
		return nil, err
	}

	diary := toDomainDiary(
		diarydb.Diary{
			ID:          row.ID,
			Name:        row.Name,
			Description: row.Description,
			OwnerID:     row.OwnerID,
			IsPrivate:   row.IsPrivate,
			CreatedAt:   row.CreatedAt,
			UpdatedAt:   row.UpdatedAt,
			DeletedAt:   row.DeletedAt,
		},
	)

	diary.EffectivePermission = permission

	return diary, nil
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
			"list accessible diaries: %w",
			err,
		)
	}

	diaries := make(
		[]*domain.Diary,
		0,
		len(rows),
	)

	for _, row := range rows {

		permission, err := decodeEffectivePermission(
			row.EffectivePermission,
		)

		if err != nil {
			return nil, err
		}

		diary := toDomainDiary(
			diarydb.Diary{
				ID:          row.ID,
				Name:        row.Name,
				Description: row.Description,
				OwnerID:     row.OwnerID,
				IsPrivate:   row.IsPrivate,
				CreatedAt:   row.CreatedAt,
				UpdatedAt:   row.UpdatedAt,
				DeletedAt:   row.DeletedAt,
			},
		)

		diary.EffectivePermission = permission

		diaries = append(diaries, diary)
	}

	return diaries, nil
}

func decodeEffectivePermission(
	value any,
) (authorization.Permission, error) {

	var permission authorization.Permission

	switch v := value.(type) {

	case string:
		permission = authorization.Permission(v)

	case []byte:
		permission = authorization.Permission(
			string(v),
		)

	case sql.NullString:

		if v.Valid {
			permission = authorization.Permission(
				v.String,
			)
		}

	case diarydb.DiaryAccessPermission:
		permission = authorization.Permission(v)

	default:
		return authorization.PermissionNone,
			fmt.Errorf(
				"unexpected effective permission type: %T",
				value,
			)
	}

	if !permission.CanRead() {

		return authorization.PermissionNone,
			fmt.Errorf(
				"invalid effective diary permission: %q",
				permission,
			)
	}

	return permission, nil
}
