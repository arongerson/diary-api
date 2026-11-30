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
)
