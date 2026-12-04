package dto

import "time"

type EntrySearchResultResponse struct {
	ID                  int64             `json:"id"`
	DiaryID             int64             `json:"diaryId"`
	DiaryName           string            `json:"diaryName"`
	OwnerID             int64             `json:"ownerId"`
	Title               string            `json:"title"`
	Description         string            `json:"description"`
	OccurredAt          time.Time         `json:"occurredAt"`
	IsPrivate           bool              `json:"isPrivate"`
	Version             int64             `json:"version"`
	KeyValues           map[string]string `json:"keyValues"`
	EffectivePermission string            `json:"effectivePermission"`
}

type EntrySearchResponse struct {
	Items      []EntrySearchResultResponse `json:"items"`
	Pagination PaginationResponse          `json:"pagination"`
}
