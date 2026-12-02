package authorization

type Permission string

const (
	PermissionNone      Permission = "NONE"
	PermissionRead      Permission = "READ"
	PermissionReadWrite Permission = "READ_WRITE"
	PermissionOwner     Permission = "OWNER"
)

type DiaryFacts struct {
	OwnerID           int64
	IsPrivate         bool
	IsDeleted         bool
	GrantedPermission string
}

func ResolvePermission(
	actorID int64,
	diary DiaryFacts,
) Permission {

	if actorID <= 0 ||
		diary.OwnerID <= 0 ||
		diary.IsDeleted {

		return PermissionNone
	}

	if actorID == diary.OwnerID {
		return PermissionOwner
	}

	if diary.IsPrivate {
		return PermissionNone
	}

	switch diary.GrantedPermission {

	case string(PermissionRead):
		return PermissionRead

	case string(PermissionReadWrite):
		return PermissionReadWrite

	default:
		return PermissionNone
	}
}

func (p Permission) CanRead() bool {

	switch p {

	case PermissionOwner,
		PermissionReadWrite,
		PermissionRead:

		return true

	default:
		return false
	}
}

func (p Permission) CanWrite() bool {

	return p == PermissionOwner ||
		p == PermissionReadWrite
}

func (p Permission) IsOwner() bool {
	return p == PermissionOwner
}
