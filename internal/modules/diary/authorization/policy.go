package authorization

type Operation uint8

const (
	ViewDiary Operation = iota + 1
	UpdateDiary
	DeleteDiary

	CreateEntry
	ListEntries
	ViewEntry
	UpdateEntry
	DeleteEntry

	GrantAccess
	ListCollaborators
	UpdateAccess
	RevokeAccess
)

type Decision uint8

const (
	DenyNotFound Decision = iota
	DenyForbidden
	Allow
)

type EntryFacts struct {
	OwnerID   int64
	IsPrivate bool
	IsDeleted bool
}

type Context struct {
	ActorID int64
	Diary   DiaryFacts
	Entry   *EntryFacts
}

func Authorize(
	operation Operation,
	ctx Context,
) Decision {

	permission := ResolvePermission(
		ctx.ActorID,
		ctx.Diary,
	)

	// Every operation requires effective diary access.

	if !permission.CanRead() {
		return DenyNotFound
	}

	switch operation {

	case ViewDiary, ListEntries:
		return Allow

	case UpdateDiary, DeleteDiary:

		if permission.IsOwner() {
			return Allow
		}

		// Preserve the existing owner-only diary API.
		return DenyNotFound

	case CreateEntry:

		if permission.CanWrite() {
			return Allow
		}

		return DenyForbidden

	case GrantAccess,
		ListCollaborators,
		UpdateAccess,
		RevokeAccess:

		if permission.IsOwner() {
			return Allow
		}

		return DenyForbidden

	case ViewEntry,
		UpdateEntry,
		DeleteEntry:

		return authorizeEntry(
			operation,
			ctx,
			permission,
		)

	default:
		return DenyNotFound
	}
}

func authorizeEntry(
	operation Operation,
	ctx Context,
	permission Permission,
) Decision {

	entry := ctx.Entry

	if entry == nil ||
		entry.IsDeleted ||
		entry.OwnerID <= 0 {

		return DenyNotFound
	}

	ownsEntry := entry.OwnerID == ctx.ActorID

	// Private entries are visible only to their creators.

	if entry.IsPrivate && !ownsEntry {
		return DenyNotFound
	}

	switch operation {

	case ViewEntry:
		return Allow

	case UpdateEntry:

		if permission.CanWrite() {
			return Allow
		}

		return DenyForbidden

	case DeleteEntry:

		if !permission.CanWrite() {
			return DenyForbidden
		}

		if permission.IsOwner() || ownsEntry {
			return Allow
		}

		return DenyForbidden

	default:
		return DenyNotFound
	}
}
