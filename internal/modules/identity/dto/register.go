package dto

type RegisterRequest struct {
	Username string `json:"username" validate:"required,min=3,max=50,alphanumunicode"`

	Password string `json:"password" validate:"required,min=15,max=128"`

	Email string `json:"email" validate:"required,email,max=254"`

	PhoneNumber *string `json:"phoneNumber" validate:"omitempty,e164"`
}

type UserResponse struct {
	ID          int64   `json:"id"`
	Username    string  `json:"username"`
	Email       string  `json:"email"`
	PhoneNumber *string `json:"phoneNumber,omitempty"`
}
