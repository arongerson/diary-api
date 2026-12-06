package domain

type ProfileChanges struct {
	Email              *string
	PhoneNumberPresent bool
	PhoneNumber        *string
}
