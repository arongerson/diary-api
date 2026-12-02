package repository

import (
	"context"
	"fmt"

	"diary-api/internal/modules/diary/authorization"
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

	// 1. Load authorization facts under the diary lock.

	authContext, err := loadLockedAuthorization(
		ctx,
		queries,
		actorID,
		diaryID,
	)

	if err != nil {
		return nil, err
	}

	// 2. Apply the centralized authorization policy.

	if err := authorizeAccessManagement(
		authorization.ListCollaborators,
		authContext,
	); err != nil {

		return nil, err
	}

	// 3. Retrieve collaborators.
	//
	// Owners may retrieve dormant grants
	// even when the diary is private.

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
