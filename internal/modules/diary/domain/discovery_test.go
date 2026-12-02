package domain

import (
	"errors"
	"testing"

	"diary-api/internal/modules/diary/authorization"
)

func TestDiaryDiscoveryCriteriaValidate(t *testing.T) {

	tests := []struct {
		name       string
		scope      DiaryScope
		permission authorization.Permission
		limit      int32
		offset     int32
		wantErr    error
	}{
		{
			"all_diaries",
			DiaryScopeAll, "", 20, 0, nil,
		},
		{
			"owned_diaries",
			DiaryScopeOwned, "", 20, 0, nil,
		},
		{
			"shared_diaries",
			DiaryScopeShared, "", 20, 0, nil,
		},
		{
			"owner_permission",
			DiaryScopeAll,
			authorization.PermissionOwner,
			20, 0, nil,
		},
		{
			"read_permission",
			DiaryScopeAll,
			authorization.PermissionRead,
			20, 0, nil,
		},
		{
			"read_write_permission",
			DiaryScopeShared,
			authorization.PermissionReadWrite,
			20, 0, nil,
		},
		{
			"incompatible_filters_are_valid",
			DiaryScopeOwned,
			authorization.PermissionRead,
			20, 0, nil,
		},
		{
			"invalid_scope",
			"public", "", 20, 0,
			ErrInvalidDiaryScope,
		},
		{
			"empty_scope",
			"", "", 20, 0,
			ErrInvalidDiaryScope,
		},
		{
			"uppercase_scope",
			"OWNED", "", 20, 0,
			ErrInvalidDiaryScope,
		},
		{
			"invalid_permission",
			DiaryScopeAll, "ADMIN", 20, 0,
			ErrInvalidDiaryPermission,
		},
		{
			"none_permission",
			DiaryScopeAll,
			authorization.PermissionNone,
			20, 0,
			ErrInvalidDiaryPermission,
		},
		{
			"lowercase_permission",
			DiaryScopeAll, "read", 20, 0,
			ErrInvalidDiaryPermission,
		},
		{
			"minimum_limit",
			DiaryScopeAll, "", 1, 0, nil,
		},
		{
			"maximum_limit",
			DiaryScopeAll, "", 100, 0, nil,
		},
		{
			"zero_limit",
			DiaryScopeAll, "", 0, 0,
			ErrInvalidPagination,
		},
		{
			"excessive_limit",
			DiaryScopeAll, "", 101, 0,
			ErrInvalidPagination,
		},
		{
			"negative_offset",
			DiaryScopeAll, "", 20, -1,
			ErrInvalidPagination,
		},
		{
			"positive_offset",
			DiaryScopeAll, "", 20, 100, nil,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			criteria := DiaryDiscoveryCriteria{
				Scope:      tt.scope,
				Permission: tt.permission,
				Limit:      tt.limit,
				Offset:     tt.offset,
			}

			err := criteria.Validate()

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected %v, got %v",
					tt.wantErr,
					err,
				)
			}
		})
	}
}
