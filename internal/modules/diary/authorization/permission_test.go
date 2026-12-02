package authorization

import "testing"

func TestResolvePermission(t *testing.T) {

	tests := []struct {
		name    string
		actorID int64
		diary   DiaryFacts
		want    Permission
	}{
		{
			name:    "owner_of_shareable_diary",
			actorID: 1,
			diary: DiaryFacts{
				OwnerID: 1,
			},
			want: PermissionOwner,
		},
		{
			name:    "owner_of_private_diary",
			actorID: 1,
			diary: DiaryFacts{
				OwnerID:   1,
				IsPrivate: true,
			},
			want: PermissionOwner,
		},
		{
			name:    "read_collaborator",
			actorID: 2,
			diary: DiaryFacts{
				OwnerID:           1,
				GrantedPermission: "READ",
			},
			want: PermissionRead,
		},
		{
			name:    "read_write_collaborator",
			actorID: 2,
			diary: DiaryFacts{
				OwnerID:           1,
				GrantedPermission: "READ_WRITE",
			},
			want: PermissionReadWrite,
		},
		{
			name:    "unrelated_user",
			actorID: 2,
			diary: DiaryFacts{
				OwnerID: 1,
			},
			want: PermissionNone,
		},
		{
			name:    "dormant_read_grant",
			actorID: 2,
			diary: DiaryFacts{
				OwnerID:           1,
				IsPrivate:         true,
				GrantedPermission: "READ",
			},
			want: PermissionNone,
		},
		{
			name:    "dormant_read_write_grant",
			actorID: 2,
			diary: DiaryFacts{
				OwnerID:           1,
				IsPrivate:         true,
				GrantedPermission: "READ_WRITE",
			},
			want: PermissionNone,
		},
		{
			name:    "deleted_diary_owner",
			actorID: 1,
			diary: DiaryFacts{
				OwnerID:   1,
				IsDeleted: true,
			},
			want: PermissionNone,
		},
		{
			name:    "deleted_diary_collaborator",
			actorID: 2,
			diary: DiaryFacts{
				OwnerID:           1,
				IsDeleted:         true,
				GrantedPermission: "READ_WRITE",
			},
			want: PermissionNone,
		},
		{
			name:    "unknown_permission",
			actorID: 2,
			diary: DiaryFacts{
				OwnerID:           1,
				GrantedPermission: "ADMIN",
			},
			want: PermissionNone,
		},
		{
			name:    "forged_owner_permission",
			actorID: 2,
			diary: DiaryFacts{
				OwnerID:           1,
				GrantedPermission: "OWNER",
			},
			want: PermissionNone,
		},
		{
			name:    "invalid_actor",
			actorID: 0,
			diary: DiaryFacts{
				OwnerID: 1,
			},
			want: PermissionNone,
		},
		{
			name:    "negative_actor",
			actorID: -1,
			diary: DiaryFacts{
				OwnerID: 1,
			},
			want: PermissionNone,
		},
		{
			name:    "invalid_diary_owner",
			actorID: 2,
			diary: DiaryFacts{
				OwnerID:           0,
				GrantedPermission: "READ_WRITE",
			},
			want: PermissionNone,
		},
		{
			name:    "ownership_overrides_grant",
			actorID: 1,
			diary: DiaryFacts{
				OwnerID:           1,
				GrantedPermission: "READ",
			},
			want: PermissionOwner,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			got := ResolvePermission(
				tt.actorID,
				tt.diary,
			)

			if got != tt.want {
				t.Errorf(
					"expected %s, got %s",
					tt.want,
					got,
				)
			}
		})
	}
}

func TestPermissionCapabilities(t *testing.T) {

	tests := []struct {
		permission Permission
		canRead    bool
		canWrite   bool
		isOwner    bool
	}{
		{
			PermissionOwner,
			true, true, true,
		},
		{
			PermissionReadWrite,
			true, true, false,
		},
		{
			PermissionRead,
			true, false, false,
		},
		{
			PermissionNone,
			false, false, false,
		},
		{
			Permission("UNKNOWN"),
			false, false, false,
		},
		{
			Permission(""),
			false, false, false,
		},
	}

	for _, tt := range tests {

		t.Run(string(tt.permission), func(t *testing.T) {

			if tt.permission.CanRead() != tt.canRead {
				t.Error("incorrect read capability")
			}

			if tt.permission.CanWrite() != tt.canWrite {
				t.Error("incorrect write capability")
			}

			if tt.permission.IsOwner() != tt.isOwner {
				t.Error("incorrect ownership capability")
			}
		})
	}
}
