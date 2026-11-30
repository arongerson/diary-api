package dto

type EntryPageResponse struct {
	Items      []EntryResponse `json:"items"`
	Page       int32           `json:"page"`
	Size       int32           `json:"size"`
	TotalItems int64           `json:"totalItems"`
	TotalPages int64           `json:"totalPages"`
	HasNext    bool            `json:"hasNext"`
}
