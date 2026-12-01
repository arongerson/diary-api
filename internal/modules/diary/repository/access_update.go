package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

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
			"lock diary for permission update: %w",
			err,
		)
	}

	// 2. Verify ownership.

	if diary.OwnerID != actorID {

		if diary.IsPrivate {
			return nil, domain.ErrDiaryNotFound
		}

		actorAccess, err :=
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
				"check permission management access: %w",
				err,
			)
		}

		actorPermission := domain.AccessPermission(
			actorAccess.Permission,
		)

		if actorPermission.IsValid() {
			return nil,
				domain.ErrAccessManagementForbidden
		}

		return nil, domain.ErrDiaryNotFound
	}

	// 3. Owners do not have collaborator permissions.

	if targetUserID == diary.OwnerID {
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
