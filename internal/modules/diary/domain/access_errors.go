package domain

import "errors"

var (
	ErrInvalidAccessGrant = errors.New(
		"invalid access grant",
	)

	ErrSelfAccessGrant = errors.New(
		"cannot grant access to yourself",
	)

	ErrAccessManagementForbidden = errors.New(
		"access management forbidden",
	)

	ErrTargetUserNotFound = errors.New(
		"target user not found",
	)

	ErrDiaryIsPrivate = errors.New(
		"diary is private",
	)

	ErrDiaryAccessExists = errors.New(
		"diary access already exists",
	)
)
