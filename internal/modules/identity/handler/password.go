package handler

import (
	"errors"
	"net/http"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/modules/identity/dto"
	"diary-api/internal/modules/identity/service"
	"diary-api/internal/platform/response"
	"diary-api/internal/platform/security"
)

type PasswordHandler struct {
	service *service.PasswordService
}

func NewPasswordHandler(
	passwordService *service.PasswordService,
) *PasswordHandler {

	return &PasswordHandler{
		service: passwordService,
	}
}

func (h *PasswordHandler) ChangePassword(
	w http.ResponseWriter,
	r *http.Request,
) {

	w.Header().Set("Cache-Control", "no-store")

	userID, ok := security.UserIDFromContext(
		r.Context(),
	)

	if !ok {
		writeProfileUnauthorized(w)
		return
	}

	var request dto.ChangePasswordRequest

	if err := decodeAccountRequest(
		w,
		r,
		&request,
	); err != nil {

		writeInvalidAccountRequest(w)
		return
	}

	err := h.service.ChangePassword(
		domain.WithTOTPCode(
			r.Context(),
			request.TOTPCode,
		),
		userID,
		request.CurrentPassword,
		request.NewPassword,
	)

	if err != nil {
		writePasswordError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *PasswordHandler) ForgotPassword(
	w http.ResponseWriter,
	r *http.Request,
) {

	w.Header().Set("Cache-Control", "no-store")

	var request dto.ForgotPasswordRequest

	if err := decodeAccountRequest(
		w,
		r,
		&request,
	); err != nil {

		writeInvalidAccountRequest(w)
		return
	}

	err := h.service.ForgotPassword(
		r.Context(),
		request.Email,
	)

	if err != nil {
		writePasswordError(w, err)
		return
	}

	response.Success(
		w,
		http.StatusAccepted,
		map[string]string{
			"message": "If the account is eligible, " +
				"password reset instructions will be sent.",
		},
	)
}

func (h *PasswordHandler) ResetPassword(
	w http.ResponseWriter,
	r *http.Request,
) {

	w.Header().Set("Cache-Control", "no-store")

	var request dto.ResetPasswordRequest

	if err := decodeAccountRequest(
		w,
		r,
		&request,
	); err != nil {

		writeInvalidAccountRequest(w)
		return
	}

	err := h.service.ResetPassword(
		r.Context(),
		request.Email,
		request.Code,
		request.NewPassword,
	)

	if err != nil {
		writePasswordError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func writePasswordError(
	w http.ResponseWriter,
	err error,
) {

	switch {

	case errors.Is(err, domain.ErrInvalidNewPassword):

		response.Error(
			w,
			http.StatusBadRequest,
			"INVALID_NEW_PASSWORD",
			"Password must contain 15 to 128 characters",
			nil,
		)

	case errors.Is(err, domain.ErrPasswordUnchanged):

		response.Error(
			w,
			http.StatusBadRequest,
			"PASSWORD_UNCHANGED",
			"New password must differ from current password",
			nil,
		)

	case errors.Is(err, domain.ErrInvalidResetCode):

		response.Error(
			w,
			http.StatusBadRequest,
			"INVALID_RESET_CODE",
			"Invalid or expired password reset code",
			nil,
		)

	default:
		writeAccountError(w, err)
	}
}
