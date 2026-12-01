package domain

type DiaryCollaborator struct {
	DiaryAccess
	Username string
}

type DiaryAccessPage struct {
	Items   []*DiaryCollaborator
	Limit   int32
	Offset  int32
	HasMore bool
}
