package dto

import "encoding/json"

type UpdateProfileRequest struct {
	Email           json.RawMessage `json:"email"`
	PhoneNumber     json.RawMessage `json:"phoneNumber"`
	CurrentPassword string          `json:"currentPassword"`
	TOTPCode        string          `json:"totpCode"`
}

type DeleteAccountRequest struct {
	CurrentPassword string `json:"currentPassword"`
	TOTPCode        string `json:"totpCode"`
}
