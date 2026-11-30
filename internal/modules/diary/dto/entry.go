package dto

import (
	"time"

	"diary-api/internal/platform/patch"
)

type EntryLocationRequest struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
}

type CreateEntryRequest struct {
	Title       string                `json:"title"`
	Description *string               `json:"description"`
	OccurredAt  time.Time             `json:"occurredAt"`
	Location    *EntryLocationRequest `json:"location"`

	KeyValues map[string]*string `json:"keyValues"`

	IsPrivate patch.Field[bool] `json:"isPrivate"`
}

type EntryLocationResponse struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type EntryResponse struct {
	ID          int64                  `json:"id"`
	DiaryID     int64                  `json:"diaryId"`
	OwnerID     int64                  `json:"ownerId"`
	Title       string                 `json:"title"`
	Description string                 `json:"description"`
	OccurredAt  time.Time              `json:"occurredAt"`
	Location    *EntryLocationResponse `json:"location"`
	KeyValues   map[string]string      `json:"keyValues"`
	IsPrivate   bool                   `json:"isPrivate"`
	Version     int64                  `json:"version"`
	UpdatedBy   int64                  `json:"updatedBy"`
	CreatedAt   time.Time              `json:"createdAt"`
	UpdatedAt   time.Time              `json:"updatedAt"`
}
