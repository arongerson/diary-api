package dto

type PaginationResponse struct {
	Limit   int32 `json:"limit"`
	Offset  int32 `json:"offset"`
	HasMore bool  `json:"hasMore"`
}

type DiaryListResponse struct {
	Items      []DiaryResponse    `json:"items"`
	Pagination PaginationResponse `json:"pagination"`
}
