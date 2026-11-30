package domain

import "time"

type EntryFilter struct {
	Page int32
	Size int32
	From *time.Time
	To   *time.Time
}

type EntryPage struct {
	Items      []*DiaryEntry
	Page       int32
	Size       int32
	TotalItems int64
	TotalPages int64
	HasNext    bool
}
