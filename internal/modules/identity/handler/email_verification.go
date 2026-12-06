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

type EmailVerificationHandler struct {
	service *service.EmailVerificationService
}

func NewEmailVerificationHandler(
	verificationService *service.EmailVerificationService,
) *EmailVerificationHandler {

	return &EmailVerificationHandler{
		service: verificationService,
	}
}

func (h *EmailVerificationHandler) RequestVerification(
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

	err := h.service.RequestVerification(
		r.Context(),
		userID,
	)

	if err != nil {
		writeEmailVerificationError(w, err)
		return
	}

	response.Success(
		w,
		http.StatusAccepted,
		map[string]string{
			"message": "Email verification code sent.",
		},
	)
}

func (h *EmailVerificationHandler) VerifyEmail(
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

	var request dto.VerifyEmailRequest

	if err := decodeAccountRequest(
		w,
		r,
		&request,
	); err != nil {

		writeInvalidAccountRequest(w)
		return
	}

	err := h.service.VerifyEmail(
		r.Context(),
		userID,
		request.Code,
	)

	if err != nil {
		writeEmailVerificationError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func writeEmailVerificationError(
	w http.ResponseWriter,
	err error,
) {

	switch {

	case errors.Is(
		err,
		domain.ErrInvalidEmailVerificationCode,
	):

		response.Error(
			w,
			http.StatusBadRequest,
			"INVALID_EMAIL_VERIFICATION_CODE",
			"Invalid or expired email verification code",
			nil,
		)

	case errors.Is(
		err,
		domain.ErrEmailAlreadyVerified,
	):

		response.Error(
			w,
			http.StatusConflict,
			"EMAIL_ALREADY_VERIFIED",
			"Email address is already verified",
			nil,
		)

	case errors.Is(
		err,
		domain.ErrEmailVerificationRateLimited,
	):

		response.Error(
			w,
			http.StatusTooManyRequests,
			"EMAIL_VERIFICATION_RATE_LIMITED",
			"Too many verification requests. Try again later.",
			nil,
		)

	default:
		writeAccountError(w, err)
	}
}
