package dto

import "encoding/json"

type UpdateEntryRequest struct {
	Version     int64           `json:"version"`
	Title       json.RawMessage `json:"title"`
	Description json.RawMessage `json:"description"`
	OccurredAt  json.RawMessage `json:"occurredAt"`
	Location    json.RawMessage `json:"location"`
	KeyValues   json.RawMessage `json:"keyValues"`
	IsPrivate   json.RawMessage `json:"isPrivate"`
}

type EntryUpdateLocationRequest struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
}
