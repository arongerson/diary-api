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

func (r *AccessRepository) UpdatePermission(
	ctx context.Context,
	actorID int64,
	diaryID int64,
	targetUserID int64,
	permission domain.AccessPermission,
) (*domain.DiaryAccess, error) {

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return nil, fmt.Errorf(
			"begin permission update transaction: %w",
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
		authorization.UpdateAccess,
		authContext,
	); err != nil {

		return nil, err
	}

	// 3. Owners do not have collaborator permissions.

	if targetUserID == authContext.Diary.OwnerID {
		return nil, domain.ErrCannotModifyOwnerAccess
	}

	// 4. Verify the target user exists and is active.

	_, err = queries.GetActiveAccessTargetForUpdate(
		ctx,
		targetUserID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrAccessGrantNotFound
	}

	if err != nil {
		return nil, fmt.Errorf(
			"lock permission update target: %w",
			err,
		)
	}

	// 5. Retrieve the existing grant.

	grantParams :=
		diarydb.GetAccessGrantForPermissionUpdateParams{
			DiaryID: diaryID,
			UserID:  targetUserID,
		}

	grant, err :=
		queries.GetAccessGrantForPermissionUpdate(
			ctx,
			grantParams,
		)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrAccessGrantNotFound
	}

	if err != nil {
		return nil, fmt.Errorf(
			"lock existing access grant: %w",
			err,
		)
	}

	// 6. Only update if the permission has changed.

	if domain.AccessPermission(grant.Permission) !=
		permission {

		err = queries.UpdateDiaryAccessPermission(
			ctx,
			diarydb.UpdateDiaryAccessPermissionParams{
				Permission: diarydb.DiaryAccessPermission(
					permission,
				),
				DiaryID: diaryID,
				UserID:  targetUserID,
			},
		)

		if err != nil {
			return nil, fmt.Errorf(
				"update diary access permission: %w",
				err,
			)
		}

		// 7. Retrieve the updated grant.

		grant, err =
			queries.GetAccessGrantForPermissionUpdate(
				ctx,
				grantParams,
			)

		if err != nil {
			return nil, fmt.Errorf(
				"retrieve updated access grant: %w",
				err,
			)
		}
	}

	// 8. Commit the transaction.

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf(
			"commit permission update transaction: %w",
			err,
		)
	}

	return &domain.DiaryAccess{
		DiaryID: grant.DiaryID,
		UserID:  grant.UserID,
		Permission: domain.AccessPermission(
			grant.Permission,
		),
		GrantedBy: grant.GrantedBy,
		CreatedAt: grant.CreatedAt,
		UpdatedAt: grant.UpdatedAt,
	}, nil
}
