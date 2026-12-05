package dto

import "time"

type AttachmentResponse struct {
	ID               int64     `json:"id"`
	EntryID          int64     `json:"entryId"`
	MediaType        string    `json:"mediaType"`
	OriginalFilename string    `json:"originalFilename"`
	ContentType      string    `json:"contentType"`
	SizeBytes        int64     `json:"sizeBytes"`
	SortOrder        int32     `json:"sortOrder"`
	UploadedBy       int64     `json:"uploadedBy"`
	CreatedAt        time.Time `json:"createdAt"`
}
