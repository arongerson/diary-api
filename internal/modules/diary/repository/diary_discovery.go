package repository

import (
	"context"
	"fmt"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/repository/diarydb"
)

func (r *DiaryRepository) ListAccessibleFiltered(
	ctx context.Context,
	userID int64,
	criteria domain.DiaryDiscoveryCriteria,
) ([]*domain.Diary, error) {

	rows, err := r.queries.ListAccessibleDiariesFiltered(
		ctx,
		diarydb.ListAccessibleDiariesFilteredParams{
			Column1: userID,
			Column2: string(criteria.Scope),
			Column3: string(criteria.Permission),
			Limit:   criteria.Limit,
			Offset:  criteria.Offset,
		},
	)

	if err != nil {
		return nil, fmt.Errorf(
			"list filtered accessible diaries: %w",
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
			return nil, fmt.Errorf(
				"decode permission for diary %d: %w",
				row.ID,
				err,
			)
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
