package dto

import "time"

type CreateDiaryRequest struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	IsPrivate   *bool   `json:"isPrivate"`
}

type DiaryResponse struct {
	ID                  int64     `json:"id"`
	Name                string    `json:"name"`
	Description         *string   `json:"description"`
	OwnerID             int64     `json:"ownerId"`
	IsPrivate           bool      `json:"isPrivate"`
	EffectivePermission string    `json:"effectivePermission"`
	CreatedAt           time.Time `json:"createdAt"`
	UpdatedAt           time.Time `json:"updatedAt"`
}
