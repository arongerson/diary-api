package domain

type DiaryUpdate struct {
	Name               *string
	DescriptionPresent bool
	Description        *string
	IsPrivate          *bool
}

func (u DiaryUpdate) IsEmpty() bool {
	return u.Name == nil &&
		!u.DescriptionPresent &&
		u.IsPrivate == nil
}
