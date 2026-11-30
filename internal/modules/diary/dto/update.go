package dto

import "diary-api/internal/platform/patch"

type UpdateDiaryRequest struct {
	Name        patch.Field[string] `json:"name"`
	Description patch.Field[string] `json:"description"`
	IsPrivate   patch.Field[bool]   `json:"isPrivate"`
}
