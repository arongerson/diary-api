package domain

import "errors"

var (
	ErrDiaryNotFound = errors.New("diary not found")

	ErrInvalidDiary = errors.New("invalid diary")

	ErrInvalidOwner = errors.New("invalid diary owner")
)
