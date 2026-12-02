package domain

import "errors"

var (
	ErrDiaryNotFound = errors.New("diary not found")

	ErrInvalidDiary = errors.New("invalid diary")

	ErrInvalidOwner = errors.New("invalid diary owner")

	ErrInvalidDiaryID = errors.New("invalid diary ID")

	ErrInvalidPagination = errors.New("invalid pagination")

	ErrEmptyDiaryUpdate = errors.New(
		"no diary update fields supplied",
	)

	ErrInvalidDiaryName = errors.New(
		"invalid diary name",
	)

	ErrInvalidDiaryDescription = errors.New(
		"invalid diary description",
	)

	ErrAccessGrantNotFound = errors.New(
		"access grant not found",
	)

	ErrInvalidAccessTarget = errors.New(
		"invalid access target",
	)

	ErrCannotModifyOwnerAccess = errors.New(
		"cannot modify diary owner access",
	)

	ErrInvalidPermissionUpdate = errors.New(
		"invalid permission update",
	)

	ErrCannotRevokeOwnerAccess = errors.New(
		"cannot revoke diary owner access",
	)
)
