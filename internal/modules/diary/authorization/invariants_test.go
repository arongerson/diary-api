package authorization

import "testing"

func FuzzAuthorizationInvariants(f *testing.F) {

	// Seed: diary owner accessing a shared entry.
	f.Add(
		int64(1),
		int64(1),
		int64(2),
		uint8(0),
		uint8(ViewEntry),
		false,
		false,
		false,
		false,
	)

	// Seed: READ collaborator attempting creation.
	f.Add(
		int64(2),
		int64(1),
		int64(2),
		uint8(1),
		uint8(CreateEntry),
		false,
		false,
		false,
		false,
	)

	// Seed: READ_WRITE collaborator updating an entry.
	f.Add(
		int64(2),
		int64(1),
		int64(3),
		uint8(2),
		uint8(UpdateEntry),
		false,
		false,
		false,
		false,
	)

	// Seed: diary owner accessing another user's
	// private entry.
	f.Add(
		int64(1),
		int64(1),
		int64(2),
		uint8(0),
		uint8(ViewEntry),
		false,
		false,
		true,
		false,
	)

	// Seed: collaborator accessing a private diary.
	f.Add(
		int64(2),
		int64(1),
		int64(2),
		uint8(2),
		uint8(ViewEntry),
		true,
		false,
		false,
		false,
	)

	// Seed: deleted diary.
	f.Add(
		int64(1),
		int64(1),
		int64(1),
		uint8(0),
		uint8(DeleteEntry),
		false,
		true,
		false,
		false,
	)

	// Seed: unknown operation.
	f.Add(
		int64(1),
		int64(1),
		int64(1),
		uint8(0),
		uint8(255),
		false,
		false,
		false,
		false,
	)

	f.Fuzz(func(
		t *testing.T,
		actorID int64,
		diaryOwnerID int64,
		entryOwnerID int64,
		grantValue uint8,
		operationValue uint8,
		diaryPrivate bool,
		diaryDeleted bool,
		entryPrivate bool,
		entryDeleted bool,
	) {

		grants := []string{
			"",
			"READ",
			"READ_WRITE",
			"INVALID",
			"OWNER",
		}

		grant := grants[int(grantValue)%len(grants)]

		operation := Operation(operationValue)

		ctx := Context{
			ActorID: actorID,
			Diary: DiaryFacts{
				OwnerID:           diaryOwnerID,
				IsPrivate:         diaryPrivate,
				IsDeleted:         diaryDeleted,
				GrantedPermission: grant,
			},
			Entry: &EntryFacts{
				OwnerID:   entryOwnerID,
				IsPrivate: entryPrivate,
				IsDeleted: entryDeleted,
			},
		}

		decision := Authorize(operation, ctx)

		// Invariant 1:
		// Invalid identities must never receive access.

		if actorID <= 0 || diaryOwnerID <= 0 {
			if decision != DenyNotFound {
				t.Fatalf(
					"invalid identity authorized: %+v",
					ctx,
				)
			}

			return
		}

		// Invariant 2:
		// Deleted diaries are inaccessible to everyone.

		if diaryDeleted {
			if decision != DenyNotFound {
				t.Fatalf(
					"deleted diary accessible: %+v",
					ctx,
				)
			}

			return
		}

		isOwner := actorID == diaryOwnerID

		hasDiaryAccess := isOwner ||
			(!diaryPrivate &&
				(grant == "READ" ||
					grant == "READ_WRITE"))

		// Invariant 3:
		// Every operation requires effective diary access.

		if !hasDiaryAccess {
			if decision != DenyNotFound {
				t.Fatalf(
					"operation allowed without diary access: "+
						"operation=%d context=%+v decision=%d",
					operation,
					ctx,
					decision,
				)
			}

			return
		}

		// Invariant 4:
		// Unknown operations must fail closed.

		if operation < ViewDiary ||
			operation > RevokeAccess {

			if decision != DenyNotFound {
				t.Fatalf(
					"unknown operation accepted: %d",
					operation,
				)
			}

			return
		}

		// Invariant 5:
		// Accessible diaries may be viewed and listed.

		switch operation {
		case ViewDiary, ListEntries:
			if decision != Allow {
				t.Fatalf(
					"accessible diary denied: %+v",
					ctx,
				)
			}
		}

		// Invariant 6:
		// Diary mutations and collaborator management
		// require ownership.

		switch operation {

		case UpdateDiary, DeleteDiary:

			expected := DenyNotFound

			if isOwner {
				expected = Allow
			}

			if decision != expected {
				t.Fatalf(
					"incorrect diary mutation decision: "+
						"expected=%d actual=%d",
					expected,
					decision,
				)
			}

		case GrantAccess,
			ListCollaborators,
			UpdateAccess,
			RevokeAccess:

			expected := DenyForbidden

			if isOwner {
				expected = Allow
			}

			if decision != expected {
				t.Fatalf(
					"incorrect access management decision: "+
						"expected=%d actual=%d",
					expected,
					decision,
				)
			}
		}

		canWrite := isOwner ||
			grant == "READ_WRITE"

		// Invariant 7:
		// Entry creation requires write permission.

		if operation == CreateEntry {

			expected := DenyForbidden

			if canWrite {
				expected = Allow
			}

			if decision != expected {
				t.Fatalf(
					"incorrect entry creation decision: "+
						"expected=%d actual=%d",
					expected,
					decision,
				)
			}

			return
		}

		// The remaining invariants apply only
		// to operations on an existing entry.

		switch operation {
		case ViewEntry, UpdateEntry, DeleteEntry:
		default:
			return
		}

		ownsEntry := actorID == entryOwnerID

		// Invariant 8:
		// Invalid, deleted or invisible entries
		// must never be accessible.

		if entryOwnerID <= 0 ||
			entryDeleted ||
			(entryPrivate && !ownsEntry) {

			if decision != DenyNotFound {
				t.Fatalf(
					"inaccessible entry exposed: %+v",
					ctx,
				)
			}

			return
		}

		// Invariant 9:
		// Visible entries may always be viewed.

		if operation == ViewEntry {

			if decision != Allow {
				t.Fatalf(
					"visible entry denied: %+v",
					ctx,
				)
			}

			return
		}

		// Invariant 10:
		// Entry updates require write permission.

		if operation == UpdateEntry {

			expected := DenyForbidden

			if canWrite {
				expected = Allow
			}

			if decision != expected {
				t.Fatalf(
					"incorrect entry update decision: "+
						"expected=%d actual=%d",
					expected,
					decision,
				)
			}

			return
		}

		// Invariant 11:
		// Entry deletion requires write permission
		// and ownership of either the diary or entry.

		if operation == DeleteEntry {

			expected := DenyForbidden

			if canWrite &&
				(isOwner || ownsEntry) {

				expected = Allow
			}

			if decision != expected {
				t.Fatalf(
					"incorrect entry deletion decision: "+
						"expected=%d actual=%d",
					expected,
					decision,
				)
			}
		}
	})
}
