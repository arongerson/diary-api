package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/repository/diarydb"

	"github.com/go-sql-driver/mysql"
)

type AccessRepository struct {
	db      *sql.DB
	queries *diarydb.Queries
}

func NewAccessRepository(
	db *sql.DB,
) *AccessRepository {
	return &AccessRepository{
		db:      db,
		queries: diarydb.New(db),
	}
}

func (r *AccessRepository) Grant(
	ctx context.Context,
	actorID int64,
	diaryID int64,
	targetUserID int64,
	permission domain.AccessPermission,
) (*domain.DiaryAccess, error) {

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return nil, fmt.Errorf(
			"begin access grant transaction: %w",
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
			"lock diary for access grant: %w",
			err,
		)
	}

	// 2. Verify ownership.

	if diary.OwnerID != actorID {

		// A private diary is invisible to non-owners.

		if diary.IsPrivate {
			return nil, domain.ErrDiaryNotFound
		}

		// Distinguish collaborators from unrelated users.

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
				"check actor diary access: %w",
				err,
			)
		}

		switch string(access.Permission) {
		case "READ", "READ_WRITE":
			return nil,
				domain.ErrAccessManagementForbidden

		default:
			return nil, domain.ErrDiaryNotFound
		}
	}

	// 3. Reject new grants on private diaries.

	if diary.IsPrivate {
		return nil, domain.ErrDiaryIsPrivate
	}

	// 4. Prevent granting access to the owner.

	if targetUserID == actorID {
		return nil, domain.ErrSelfAccessGrant
	}

	// 5. Verify and lock the target user.

	_, err = queries.LockAccessTargetUser(
		ctx,
		targetUserID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrTargetUserNotFound
	}

	if err != nil {
		return nil, fmt.Errorf(
			"lock access target user: %w",
			err,
		)
	}

	// 6. Create the grant.

	err = queries.CreateDiaryAccess(
		ctx,
		diarydb.CreateDiaryAccessParams{
			DiaryID: diaryID,
			UserID:  targetUserID,
			Permission: diarydb.DiaryAccessPermission(
				permission,
			),
			GrantedBy: actorID,
		},
	)

	if err != nil {
		var mysqlErr *mysql.MySQLError

		if errors.As(err, &mysqlErr) &&
			mysqlErr.Number == 1062 {

			return nil, domain.ErrDiaryAccessExists
		}

		return nil, fmt.Errorf(
			"create diary access: %w",
			err,
		)
	}

	// 7. Retrieve the persisted record.

	row, err := queries.GetDiaryAccess(
		ctx,
		diarydb.GetDiaryAccessParams{
			DiaryID: diaryID,
			UserID:  targetUserID,
		},
	)

	if err != nil {
		return nil, fmt.Errorf(
			"retrieve created diary access: %w",
			err,
		)
	}

	// 8. Commit.

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf(
			"commit diary access grant: %w",
			err,
		)
	}

	return toDomainAccess(row), nil
}

func toDomainAccess(
	row diarydb.DiaryAccess,
) *domain.DiaryAccess {
	return &domain.DiaryAccess{
		DiaryID: row.DiaryID,
		UserID:  row.UserID,
		Permission: domain.AccessPermission(
			row.Permission,
		),
		GrantedBy: row.GrantedBy,
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}
