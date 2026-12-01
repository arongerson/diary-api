package dto

type DiaryCollaboratorResponse struct {
	DiaryAccessResponse
	Username string `json:"username"`
}

type DiaryAccessListResponse struct {
	Items      []DiaryCollaboratorResponse `json:"items"`
	Pagination PaginationResponse          `json:"pagination"`
}
