package domain

type DiaryPage struct {
	Items   []*Diary
	Limit   int32
	Offset  int32
	HasMore bool
}
