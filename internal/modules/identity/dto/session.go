package dto

import "time"

type SessionResponse struct {
	ID              int64     `json:"id"`
	UserAgent       *string   `json:"userAgent"`
	IPAddress       *string   `json:"ipAddress"`
	CreatedAt       time.Time `json:"createdAt"`
	ExpiresAt       time.Time `json:"expiresAt"`
	LastRefreshedAt time.Time `json:"lastRefreshedAt"`
	Current         bool      `json:"current"`
}
