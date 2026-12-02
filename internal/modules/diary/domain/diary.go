package domain

import (
	"time"

	"diary-api/internal/modules/diary/authorization"
)

type Diary struct {
	ID                  int64
	Name                string
	Description         *string
	OwnerID             int64
	IsPrivate           bool
	EffectivePermission authorization.Permission
	CreatedAt           time.Time
	UpdatedAt           time.Time
	DeletedAt           *time.Time
}
