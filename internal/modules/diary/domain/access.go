package domain

import "time"

type AccessPermission string

const (
	PermissionRead      AccessPermission = "READ"
	PermissionReadWrite AccessPermission = "READ_WRITE"
)

func (p AccessPermission) IsValid() bool {
	return p == PermissionRead ||
		p == PermissionReadWrite
}

type DiaryAccess struct {
	DiaryID    int64
	UserID     int64
	Permission AccessPermission
	GrantedBy  int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
}
