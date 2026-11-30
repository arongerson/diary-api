package domain

import "time"

type Location struct {
	Latitude  float64
	Longitude float64
}

type DiaryEntry struct {
	ID          int64
	DiaryID     int64
	OwnerID     int64
	Title       string
	Description string
	OccurredAt  time.Time
	Location    *Location
	KeyValues   map[string]string
	IsPrivate   bool
	Version     int64
	UpdatedBy   int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}
