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

// loadLockedAuthorization must be called using queries
// associated with an active transaction.
//
// The parent diary lock must remain held until the
// protected operation has committed or rolled back.

func loadLockedAuthorization(
	ctx context.Context,
	queries *diarydb.Queries,
	actorID int64,
	diaryID int64,
) (authorization.Context, error) {

	result := authorization.Context{
		ActorID: actorID,
	}

	diary, err := queries.LockDiaryForEntryUpdate(
		ctx,
		diaryID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return result, domain.ErrDiaryNotFound
	}

	if err != nil {
		return result, fmt.Errorf(
			"lock diary for authorization: %w",
			err,
		)
	}

	result.Diary = authorization.DiaryFacts{
		OwnerID:   diary.OwnerID,
		IsPrivate: diary.IsPrivate,
	}

	// Owners have implicit access.
	// Private diaries suppress collaborator grants.

	if actorID == diary.OwnerID || diary.IsPrivate {
		return result, nil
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
		return result, nil
	}

	if err != nil {
		return result, fmt.Errorf(
			"load diary access for authorization: %w",
			err,
		)
	}

	result.Diary.GrantedPermission =
		string(access.Permission)

	return result, nil
}

func authorizeAccessManagement(
	operation authorization.Operation,
	ctx authorization.Context,
) error {

	// Restrict this helper to access-management operations.

	switch operation {

	case authorization.GrantAccess,
		authorization.ListCollaborators,
		authorization.UpdateAccess,
		authorization.RevokeAccess:

	default:
		return fmt.Errorf(
			"invalid access management operation: %d",
			operation,
		)
	}

	decision := authorization.Authorize(
		operation,
		ctx,
	)

	switch decision {

	case authorization.Allow:
		return nil

	case authorization.DenyForbidden:
		return domain.ErrAccessManagementForbidden

	default:
		return domain.ErrDiaryNotFound
	}
}

func authorizeEntryCreation(
	authContext authorization.Context,
) error {

	switch authorization.Authorize(
		authorization.CreateEntry,
		authContext,
	) {

	case authorization.Allow:
		return nil

	case authorization.DenyForbidden:
		return domain.ErrEntryCreateForbidden

	default:
		return domain.ErrDiaryNotFound
	}
}

func loadLockedEntryAuthorization(
	ctx context.Context,
	queries *diarydb.Queries,
	actorID int64,
	diaryID int64,
	entryID int64,
) (authorization.Context, diarydb.DiaryEntry, error) {

	var row diarydb.DiaryEntry

	authContext, err := loadLockedAuthorization(
		ctx,
		queries,
		actorID,
		diaryID,
	)

	if errors.Is(err, domain.ErrDiaryNotFound) {
		return authContext, row, domain.ErrEntryNotFound
	}

	if err != nil {
		return authContext, row, err
	}

	// Do not retrieve the entry unless the actor
	// has effective access to the parent diary.

	if authorization.Authorize(
		authorization.ViewDiary,
		authContext,
	) != authorization.Allow {

		return authContext, row, domain.ErrEntryNotFound
	}

	row, err = queries.LockEntryForUpdate(
		ctx,
		diarydb.LockEntryForUpdateParams{
			EntryID: entryID,
			DiaryID: diaryID,
		},
	)

	if errors.Is(err, sql.ErrNoRows) {
		return authContext, row, domain.ErrEntryNotFound
	}

	if err != nil {
		return authContext, row, fmt.Errorf(
			"lock diary entry: %w",
			err,
		)
	}

	authContext.Entry = &authorization.EntryFacts{
		OwnerID:   row.OwnerID,
		IsPrivate: row.IsPrivate,
		IsDeleted: row.DeletedAt.Valid,
	}

	return authContext, row, nil
}

func authorizeEntryMutation(
	operation authorization.Operation,
	authContext authorization.Context,
) error {

	switch operation {

	case authorization.UpdateEntry,
		authorization.DeleteEntry:

	default:
		return fmt.Errorf(
			"invalid entry mutation operation: %d",
			operation,
		)
	}

	switch authorization.Authorize(
		operation,
		authContext,
	) {

	case authorization.Allow:
		return nil

	case authorization.DenyForbidden:

		if operation == authorization.UpdateEntry {
			return domain.ErrEntryUpdateForbidden
		}

		return domain.ErrEntryDeleteForbidden

	default:
		return domain.ErrEntryNotFound
	}
}
