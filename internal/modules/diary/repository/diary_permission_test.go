package repository

import (
	"database/sql"
	"testing"

	"diary-api/internal/modules/diary/authorization"
	"diary-api/internal/modules/diary/repository/diarydb"
)

func TestDecodeEffectivePermission(t *testing.T) {

	tests := []struct {
		name    string
		input   any
		want    authorization.Permission
		wantErr bool
	}{
		{
			name:  "owner",
			input: "OWNER",
			want:  authorization.PermissionOwner,
		},
		{
			name:  "read",
			input: "READ",
			want:  authorization.PermissionRead,
		},
		{
			name:  "read_write",
			input: "READ_WRITE",
			want:  authorization.PermissionReadWrite,
		},
		{
			name:  "byte_slice",
			input: []byte("READ"),
			want:  authorization.PermissionRead,
		},
		{
			name: "valid_nullable_string",
			input: sql.NullString{
				String: "READ_WRITE",
				Valid:  true,
			},
			want: authorization.PermissionReadWrite,
		},
		{
			name:  "generated_enum",
			input: diarydb.DiaryAccessPermission("READ"),
			want:  authorization.PermissionRead,
		},
		{
			name:    "none",
			input:   "NONE",
			want:    authorization.PermissionNone,
			wantErr: true,
		},
		{
			name:    "invalid_permission",
			input:   "ADMIN",
			want:    authorization.PermissionNone,
			wantErr: true,
		},
		{
			name:    "empty_permission",
			input:   "",
			want:    authorization.PermissionNone,
			wantErr: true,
		},
		{
			name:    "null_string",
			input:   sql.NullString{},
			want:    authorization.PermissionNone,
			wantErr: true,
		},
		{
			name:    "nil",
			input:   nil,
			want:    authorization.PermissionNone,
			wantErr: true,
		},
		{
			name:    "unexpected_type",
			input:   123,
			want:    authorization.PermissionNone,
			wantErr: true,
		},
		{
			name:    "lowercase_permission",
			input:   "owner",
			want:    authorization.PermissionNone,
			wantErr: true,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			got, err := decodeEffectivePermission(
				tt.input,
			)

			if (err != nil) != tt.wantErr {

				t.Fatalf(
					"expected error=%t, got %v",
					tt.wantErr,
					err,
				)
			}

			if got != tt.want {

				t.Errorf(
					"expected permission %q, got %q",
					tt.want,
					got,
				)
			}
		})
	}
}
