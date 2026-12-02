package authorization

import "testing"

func TestDiaryAuthorizationMatrix(t *testing.T) {

	actors := []struct {
		name    string
		actorID int64
		grant   string
	}{
		{"owner", 1, ""},
		{"writer", 2, "READ_WRITE"},
		{"reader", 2, "READ"},
		{"stranger", 2, ""},
	}

	operations := []struct {
		name      string
		operation Operation
		expected  [4]Decision
	}{
		{
			"view_diary",
			ViewDiary,
			[4]Decision{
				Allow, Allow, Allow, DenyNotFound,
			},
		},
		{
			"update_diary",
			UpdateDiary,
			[4]Decision{
				Allow, DenyNotFound,
				DenyNotFound, DenyNotFound,
			},
		},
		{
			"delete_diary",
			DeleteDiary,
			[4]Decision{
				Allow, DenyNotFound,
				DenyNotFound, DenyNotFound,
			},
		},
		{
			"create_entry",
			CreateEntry,
			[4]Decision{
				Allow, Allow,
				DenyForbidden, DenyNotFound,
			},
		},
		{
			"list_entries",
			ListEntries,
			[4]Decision{
				Allow, Allow, Allow, DenyNotFound,
			},
		},
		{
			"grant_access",
			GrantAccess,
			[4]Decision{
				Allow, DenyForbidden,
				DenyForbidden, DenyNotFound,
			},
		},
		{
			"list_collaborators",
			ListCollaborators,
			[4]Decision{
				Allow, DenyForbidden,
				DenyForbidden, DenyNotFound,
			},
		},
		{
			"update_access",
			UpdateAccess,
			[4]Decision{
				Allow, DenyForbidden,
				DenyForbidden, DenyNotFound,
			},
		},
		{
			"revoke_access",
			RevokeAccess,
			[4]Decision{
				Allow, DenyForbidden,
				DenyForbidden, DenyNotFound,
			},
		},
	}

	for _, op := range operations {

		for i, actor := range actors {

			t.Run(
				op.name+"/"+actor.name,
				func(t *testing.T) {

					ctx := Context{
						ActorID: actor.actorID,
						Diary: DiaryFacts{
							OwnerID:           1,
							GrantedPermission: actor.grant,
						},
					}

					got := Authorize(
						op.operation,
						ctx,
					)

					if got != op.expected[i] {

						t.Errorf(
							"expected decision %d, got %d",
							op.expected[i],
							got,
						)
					}
				},
			)
		}
	}
}

func TestEntryAuthorizationMatrix(t *testing.T) {

	actors := []struct {
		name    string
		actorID int64
		grant   string
	}{
		{"owner", 1, ""},
		{"writer", 2, "READ_WRITE"},
		{"reader", 2, "READ"},
		{"stranger", 2, ""},
	}

	scenarios := []struct {
		name      string
		operation Operation
		ownsEntry bool
		isPrivate bool
		expected  [4]Decision
	}{
		{
			"view_own_shared_entry",
			ViewEntry, true, false,
			[4]Decision{
				Allow, Allow, Allow, DenyNotFound,
			},
		},
		{
			"view_other_shared_entry",
			ViewEntry, false, false,
			[4]Decision{
				Allow, Allow, Allow, DenyNotFound,
			},
		},
		{
			"view_own_private_entry",
			ViewEntry, true, true,
			[4]Decision{
				Allow, Allow, Allow, DenyNotFound,
			},
		},
		{
			"view_other_private_entry",
			ViewEntry, false, true,
			[4]Decision{
				DenyNotFound, DenyNotFound,
				DenyNotFound, DenyNotFound,
			},
		},
		{
			"update_own_shared_entry",
			UpdateEntry, true, false,
			[4]Decision{
				Allow, Allow,
				DenyForbidden, DenyNotFound,
			},
		},
		{
			"update_other_shared_entry",
			UpdateEntry, false, false,
			[4]Decision{
				Allow, Allow,
				DenyForbidden, DenyNotFound,
			},
		},
		{
			"update_own_private_entry",
			UpdateEntry, true, true,
			[4]Decision{
				Allow, Allow,
				DenyForbidden, DenyNotFound,
			},
		},
		{
			"update_other_private_entry",
			UpdateEntry, false, true,
			[4]Decision{
				DenyNotFound, DenyNotFound,
				DenyNotFound, DenyNotFound,
			},
		},
		{
			"delete_own_shared_entry",
			DeleteEntry, true, false,
			[4]Decision{
				Allow, Allow,
				DenyForbidden, DenyNotFound,
			},
		},
		{
			"delete_other_shared_entry",
			DeleteEntry, false, false,
			[4]Decision{
				Allow, DenyForbidden,
				DenyForbidden, DenyNotFound,
			},
		},
		{
			"delete_own_private_entry",
			DeleteEntry, true, true,
			[4]Decision{
				Allow, Allow,
				DenyForbidden, DenyNotFound,
			},
		},
		{
			"delete_other_private_entry",
			DeleteEntry, false, true,
			[4]Decision{
				DenyNotFound, DenyNotFound,
				DenyNotFound, DenyNotFound,
			},
		},
	}

	for _, scenario := range scenarios {

		for i, actor := range actors {

			t.Run(
				scenario.name+"/"+actor.name,
				func(t *testing.T) {

					entryOwnerID := int64(99)

					if scenario.ownsEntry {
						entryOwnerID = actor.actorID
					}

					ctx := Context{
						ActorID: actor.actorID,
						Diary: DiaryFacts{
							OwnerID:           1,
							GrantedPermission: actor.grant,
						},
						Entry: &EntryFacts{
							OwnerID:   entryOwnerID,
							IsPrivate: scenario.isPrivate,
						},
					}

					got := Authorize(
						scenario.operation,
						ctx,
					)

					if got != scenario.expected[i] {

						t.Errorf(
							"expected decision %d, got %d",
							scenario.expected[i],
							got,
						)
					}
				},
			)
		}
	}
}

func TestAuthorizationResourceRestrictions(t *testing.T) {

	operations := []struct {
		name      string
		operation Operation
	}{
		{"view_diary", ViewDiary},
		{"update_diary", UpdateDiary},
		{"delete_diary", DeleteDiary},
		{"create_entry", CreateEntry},
		{"list_entries", ListEntries},
		{"view_entry", ViewEntry},
		{"update_entry", UpdateEntry},
		{"delete_entry", DeleteEntry},
		{"grant_access", GrantAccess},
		{"list_collaborators", ListCollaborators},
		{"update_access", UpdateAccess},
		{"revoke_access", RevokeAccess},
	}

	restrictions := []struct {
		name string
		ctx  Context
	}{
		{
			name: "deleted_diary_owner",
			ctx: Context{
				ActorID: 1,
				Diary: DiaryFacts{
					OwnerID:   1,
					IsDeleted: true,
				},
				Entry: &EntryFacts{
					OwnerID: 1,
				},
			},
		},
		{
			name: "deleted_diary_collaborator",
			ctx: Context{
				ActorID: 2,
				Diary: DiaryFacts{
					OwnerID:           1,
					IsDeleted:         true,
					GrantedPermission: "READ_WRITE",
				},
				Entry: &EntryFacts{
					OwnerID: 2,
				},
			},
		},
		{
			name: "private_diary_collaborator",
			ctx: Context{
				ActorID: 2,
				Diary: DiaryFacts{
					OwnerID:           1,
					IsPrivate:         true,
					GrantedPermission: "READ_WRITE",
				},
				Entry: &EntryFacts{
					OwnerID: 2,
				},
			},
		},
		{
			name: "revoked_collaborator",
			ctx: Context{
				ActorID: 2,
				Diary: DiaryFacts{
					OwnerID: 1,
				},
				Entry: &EntryFacts{
					OwnerID:   2,
					IsPrivate: true,
				},
			},
		},
	}

	for _, restriction := range restrictions {

		for _, op := range operations {

			t.Run(
				restriction.name+"/"+op.name,
				func(t *testing.T) {

					got := Authorize(
						op.operation,
						restriction.ctx,
					)

					if got != DenyNotFound {

						t.Errorf(
							"expected DenyNotFound, got %d",
							got,
						)
					}
				},
			)
		}
	}
}

func TestEntryResourceRestrictions(t *testing.T) {

	operations := []Operation{
		ViewEntry,
		UpdateEntry,
		DeleteEntry,
	}

	entries := []struct {
		name  string
		entry *EntryFacts
	}{
		{
			name:  "missing_entry",
			entry: nil,
		},
		{
			name: "deleted_entry",
			entry: &EntryFacts{
				OwnerID:   1,
				IsDeleted: true,
			},
		},
		{
			name: "invalid_entry_owner",
			entry: &EntryFacts{
				OwnerID: 0,
			},
		},
	}

	for _, tt := range entries {

		t.Run(tt.name, func(t *testing.T) {

			for _, operation := range operations {

				ctx := Context{
					ActorID: 1,
					Diary: DiaryFacts{
						OwnerID: 1,
					},
					Entry: tt.entry,
				}

				if Authorize(operation, ctx) != DenyNotFound {
					t.Errorf(
						"operation %d should be denied",
						operation,
					)
				}
			}
		})
	}
}

func TestUnknownOperationDenied(t *testing.T) {

	ctx := Context{
		ActorID: 1,
		Diary: DiaryFacts{
			OwnerID: 1,
		},
	}

	for _, operation := range []Operation{0, 255} {

		if Authorize(operation, ctx) != DenyNotFound {
			t.Errorf(
				"unknown operation %d was allowed",
				operation,
			)
		}
	}
}
