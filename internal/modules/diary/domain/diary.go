package domain

import "time"

type Diary struct {
	ID          int64
	Name        string
	Description *string
	OwnerID     int64
	IsPrivate   bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
	DeletedAt   *time.Time
}
