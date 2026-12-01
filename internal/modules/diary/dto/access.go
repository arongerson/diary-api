package dto

import "time"

type GrantAccessRequest struct {
	UserID     int64  `json:"userId"`
	Permission string `json:"permission"`
}

type DiaryAccessResponse struct {
	DiaryID    int64     `json:"diaryId"`
	UserID     int64     `json:"userId"`
	Permission string    `json:"permission"`
	GrantedBy  int64     `json:"grantedBy"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}
