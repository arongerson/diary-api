package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"diary-api/internal/modules/diary/authorization"
	"diary-api/internal/modules/diary/domain"
)

func TestParseDiaryDiscoveryCriteria(t *testing.T) {

	tests := []struct {
		name       string
		query      string
		scope      domain.DiaryScope
		permission authorization.Permission
		limit      int32
		offset     int32
		wantErr    error
	}{
		{
			name:  "default_values",
			scope: domain.DiaryScopeAll,
			limit: 20,
		},
		{
			name:  "explicit_all_scope",
			query: "scope=all",
			scope: domain.DiaryScopeAll,
			limit: 20,
		},
		{
			name:  "owned_scope",
			query: "scope=owned",
			scope: domain.DiaryScopeOwned,
			limit: 20,
		},
		{
			name:  "shared_scope",
			query: "scope=shared",
			scope: domain.DiaryScopeShared,
			limit: 20,
		},
		{
			name:       "owner_permission",
			query:      "permission=OWNER",
			scope:      domain.DiaryScopeAll,
			permission: authorization.PermissionOwner,
			limit:      20,
		},
		{
			name:       "read_permission",
			query:      "permission=READ",
			scope:      domain.DiaryScopeAll,
			permission: authorization.PermissionRead,
			limit:      20,
		},
		{
			name:       "read_write_permission",
			query:      "permission=READ_WRITE",
			scope:      domain.DiaryScopeAll,
			permission: authorization.PermissionReadWrite,
			limit:      20,
		},
		{
			name: "combined_filters",
			query: "scope=shared&permission=READ_WRITE" +
				"&limit=10&offset=5",
			scope:      domain.DiaryScopeShared,
			permission: authorization.PermissionReadWrite,
			limit:      10,
			offset:     5,
		},
		{
			name:       "incompatible_filters_are_valid",
			query:      "scope=owned&permission=READ",
			scope:      domain.DiaryScopeOwned,
			permission: authorization.PermissionRead,
			limit:      20,
		},
		{
			name:  "minimum_limit",
			query: "limit=1",
			scope: domain.DiaryScopeAll,
			limit: 1,
		},
		{
			name:  "maximum_limit",
			query: "limit=100",
			scope: domain.DiaryScopeAll,
			limit: 100,
		},
		{
			name:   "maximum_offset",
			query:  "offset=2147483647",
			scope:  domain.DiaryScopeAll,
			limit:  20,
			offset: 2147483647,
		},
		{
			name:    "invalid_scope",
			query:   "scope=public",
			wantErr: domain.ErrInvalidDiaryScope,
		},
		{
			name:    "empty_scope",
			query:   "scope=",
			wantErr: domain.ErrInvalidDiaryScope,
		},
		{
			name:    "uppercase_scope",
			query:   "scope=OWNED",
			wantErr: domain.ErrInvalidDiaryScope,
		},
		{
			name:    "duplicate_scope",
			query:   "scope=owned&scope=shared",
			wantErr: domain.ErrInvalidDiaryScope,
		},
		{
			name:    "identical_duplicate_scope",
			query:   "scope=owned&scope=owned",
			wantErr: domain.ErrInvalidDiaryScope,
		},
		{
			name:    "invalid_permission",
			query:   "permission=ADMIN",
			wantErr: domain.ErrInvalidDiaryPermission,
		},
		{
			name:    "empty_permission",
			query:   "permission=",
			wantErr: domain.ErrInvalidDiaryPermission,
		},
		{
			name:    "none_permission",
			query:   "permission=NONE",
			wantErr: domain.ErrInvalidDiaryPermission,
		},
		{
			name:    "lowercase_permission",
			query:   "permission=read",
			wantErr: domain.ErrInvalidDiaryPermission,
		},
		{
			name:    "duplicate_permission",
			query:   "permission=READ&permission=READ_WRITE",
			wantErr: domain.ErrInvalidDiaryPermission,
		},
		{
			name:    "zero_limit",
			query:   "limit=0",
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:    "excessive_limit",
			query:   "limit=101",
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:    "negative_limit",
			query:   "limit=-1",
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:    "empty_limit",
			query:   "limit=",
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:    "non_numeric_limit",
			query:   "limit=abc",
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:    "decimal_limit",
			query:   "limit=1.5",
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:    "duplicate_limit",
			query:   "limit=10&limit=20",
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:    "negative_offset",
			query:   "offset=-1",
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:    "empty_offset",
			query:   "offset=",
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:    "non_numeric_offset",
			query:   "offset=abc",
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:    "duplicate_offset",
			query:   "offset=0&offset=1",
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:    "offset_overflow",
			query:   "offset=2147483648",
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:    "malformed_percent_encoding",
			query:   "scope=%ZZ",
			wantErr: errInvalidDiscoveryQuery,
		},
		{
			name:    "invalid_query_separator",
			query:   "scope=owned;permission=READ",
			wantErr: errInvalidDiscoveryQuery,
		},
		{
			name:  "unknown_parameter_is_ignored",
			query: "unknown=value",
			scope: domain.DiaryScopeAll,
			limit: 20,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			request := httptest.NewRequest(
				http.MethodGet,
				"/api/v1/diaries",
				nil,
			)

			request.URL.RawQuery = tt.query

			criteria, err :=
				parseDiaryDiscoveryCriteria(request)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected error %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if tt.wantErr != nil {
				return
			}

			expected := domain.DiaryDiscoveryCriteria{
				Scope:      tt.scope,
				Permission: tt.permission,
				Limit:      tt.limit,
				Offset:     tt.offset,
			}

			if criteria != expected {
				t.Errorf(
					"expected criteria %+v, got %+v",
					expected,
					criteria,
				)
			}
		})
	}
}
