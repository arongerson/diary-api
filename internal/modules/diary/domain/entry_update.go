package domain

import "time"

type EntryLocationUpdate struct {
	Latitude  float64
	Longitude float64
}

type UpdateEntryInput struct {
	Version     int64
	Title       *string
	Description *string
	OccurredAt  *time.Time

	LocationProvided bool
	Location         *EntryLocationUpdate

	KeyValues *map[string]string
	IsPrivate *bool
}

func (input UpdateEntryInput) HasChanges() bool {
	return input.Title != nil ||
		input.Description != nil ||
		input.OccurredAt != nil ||
		input.LocationProvided ||
		input.KeyValues != nil ||
		input.IsPrivate != nil
}
