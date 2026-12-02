package domain

import (
	"errors"

	"diary-api/internal/modules/diary/authorization"
)

type DiaryScope string

const (
	DiaryScopeAll    DiaryScope = "all"
	DiaryScopeOwned  DiaryScope = "owned"
	DiaryScopeShared DiaryScope = "shared"
)

var (
	ErrInvalidDiaryScope = errors.New(
		"invalid diary scope",
	)

	ErrInvalidDiaryPermission = errors.New(
		"invalid diary permission filter",
	)
)

type DiaryDiscoveryCriteria struct {
	Scope      DiaryScope
	Permission authorization.Permission
	Limit      int32
	Offset     int32
}

func (c DiaryDiscoveryCriteria) Validate() error {

	switch c.Scope {
	case DiaryScopeAll,
		DiaryScopeOwned,
		DiaryScopeShared:
	default:
		return ErrInvalidDiaryScope
	}

	switch c.Permission {
	case "",
		authorization.PermissionOwner,
		authorization.PermissionRead,
		authorization.PermissionReadWrite:
	default:
		return ErrInvalidDiaryPermission
	}

	if c.Limit < 1 ||
		c.Limit > 100 ||
		c.Offset < 0 {

		return ErrInvalidPagination
	}

	return nil
}
