package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/repository/diarydb"
)

func (r *AccessRepository) List(
	ctx context.Context,
	actorID int64,
	diaryID int64,
	limit int32,
	offset int32,
) ([]*domain.DiaryCollaborator, error) {

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return nil, fmt.Errorf(
			"begin collaborator list transaction: %w",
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
		return nil, domain.ErrDiaryNotFound
	}

	if err != nil {
		return nil, fmt.Errorf(
			"lock diary for collaborator listing: %w",
			err,
		)
	}

	// 2. Verify ownership.

	if diary.OwnerID != actorID {

		if diary.IsPrivate {
			return nil, domain.ErrDiaryNotFound
		}

		access, err :=
			queries.LockDiaryAccessForEntryUpdate(
				ctx,
				diarydb.LockDiaryAccessForEntryUpdateParams{
					DiaryID: diaryID,
					UserID:  actorID,
				},
			)

		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrDiaryNotFound
		}

		if err != nil {
			return nil, fmt.Errorf(
				"check collaborator listing permission: %w",
				err,
			)
		}

		permission := domain.AccessPermission(
			access.Permission,
		)

		if permission.IsValid() {
			return nil,
				domain.ErrAccessManagementForbidden
		}

		return nil, domain.ErrDiaryNotFound
	}

	// 3. Retrieve collaborators.
	//
	// Do not reject private diaries here.
	// Owners may retrieve dormant grants.

	rows, err := queries.ListDiaryCollaborators(
		ctx,
		diarydb.ListDiaryCollaboratorsParams{
			DiaryID: diaryID,
			Limit:   limit,
			Offset:  offset,
		},
	)

	if err != nil {
		return nil, fmt.Errorf(
			"list diary collaborators: %w",
			err,
		)
	}

	// 4. Convert database records to domain models.

	collaborators := make(
		[]*domain.DiaryCollaborator,
		0,
		len(rows),
	)

	for _, row := range rows {
		collaborators = append(
			collaborators,
			&domain.DiaryCollaborator{
				DiaryAccess: domain.DiaryAccess{
					DiaryID: row.DiaryID,
					UserID:  row.UserID,
					Permission: domain.AccessPermission(
						row.Permission,
					),
					GrantedBy: row.GrantedBy,
					CreatedAt: row.CreatedAt,
					UpdatedAt: row.UpdatedAt,
				},
				Username: row.Username,
			},
		)
	}

	// 5. Commit.

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf(
			"commit collaborator list transaction: %w",
			err,
		)
	}

	return collaborators, nil
}
