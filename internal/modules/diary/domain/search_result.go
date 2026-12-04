package domain

import (
	"time"

	"diary-api/internal/modules/diary/authorization"
)

type EntrySearchResult struct {
	ID                  int64
	DiaryID             int64
	DiaryName           string
	OwnerID             int64
	Title               string
	Description         string
	OccurredAt          time.Time
	IsPrivate           bool
	Version             int64
	KeyValues           map[string]string
	EffectivePermission authorization.Permission
}

type EntrySearchPage struct {
	Items   []*EntrySearchResult
	Limit   int32
	Offset  int32
	HasMore bool
}
