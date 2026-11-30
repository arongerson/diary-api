package domain

import "errors"

var (
	ErrInvalidEntryTitle = errors.New(
		"invalid entry title",
	)

	ErrInvalidEntryDescription = errors.New(
		"invalid entry description",
	)

	ErrInvalidOccurredAt = errors.New(
		"invalid event timestamp",
	)

	ErrInvalidLocation = errors.New(
		"invalid geographical location",
	)

	ErrInvalidKeyValues = errors.New(
		"invalid entry metadata",
	)

	ErrEntryNotFound = errors.New(
		"diary entry not found",
	)

	ErrInvalidEntryID = errors.New(
		"invalid entry ID",
	)

	ErrInvalidEntryPagination = errors.New(
		"invalid entry pagination",
	)

	ErrInvalidEntryDateRange = errors.New(
		"invalid entry date range",
	)
)
