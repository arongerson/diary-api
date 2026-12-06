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

type TOTPHandler struct {
	service *service.TOTPService
}

func NewTOTPHandler(
	service *service.TOTPService,
) *TOTPHandler {

	return &TOTPHandler{
		service: service,
	}
}

func (h *TOTPHandler) Setup(
	w http.ResponseWriter,
	r *http.Request,
) {

	w.Header().Set("Cache-Control", "no-store")

	userID, ok := security.UserIDFromContext(
		r.Context(),
	)

	if !ok || userID <= 0 {
		writeProfileUnauthorized(w)
		return
	}

	var request dto.TOTPSetupRequest

	if err := decodeAccountRequest(
		w,
		r,
		&request,
	); err != nil {

		writeInvalidAccountRequest(w)
		return
	}

	enrollment, err := h.service.Setup(
		r.Context(),
		userID,
		request.CurrentPassword,
	)

	if err != nil {
		writeTOTPError(w, err)
		return
	}

	response.Success(
		w,
		http.StatusOK,
		dto.TOTPSetupResponse{
			Secret:     enrollment.Secret,
			OTPAuthURL: enrollment.OTPAuthURL,
			QRCode:     enrollment.QRCode,
		},
	)
}

func (h *TOTPHandler) Enable(
	w http.ResponseWriter,
	r *http.Request,
) {

	w.Header().Set(
		"Cache-Control",
		"no-store",
	)

	userID, ok := security.UserIDFromContext(
		r.Context(),
	)

	if !ok || userID <= 0 {
		writeProfileUnauthorized(w)
		return
	}

	var request dto.TOTPEnableRequest

	if err := decodeAccountRequest(
		w,
		r,
		&request,
	); err != nil {

		writeInvalidAccountRequest(w)
		return
	}

	codes, err := h.service.Enable(
		r.Context(),
		userID,
		request.CurrentPassword,
		request.Code,
	)

	if err != nil {
		writeTOTPError(w, err)
		return
	}

	response.Success(
		w,
		http.StatusOK,
		dto.RecoveryCodesResponse{
			RecoveryCodes: codes,
		},
	)
}

func writeTOTPError(
	w http.ResponseWriter,
	err error,
) {

	switch {

	case errors.Is(err, domain.ErrTOTPAlreadyEnabled):

		response.Error(
			w,
			http.StatusConflict,
			"TOTP_ALREADY_ENABLED",
			"Two-factor authentication is already enabled",
			nil,
		)

	case errors.Is(err, domain.ErrTOTPSetupRequired):

		response.Error(
			w,
			http.StatusConflict,
			"TOTP_SETUP_REQUIRED",
			"Set up two-factor authentication first",
			nil,
		)

	case errors.Is(err, domain.ErrTOTPSetupExpired):

		response.Error(
			w,
			http.StatusConflict,
			"TOTP_SETUP_EXPIRED",
			"Setup has expired. Start a new setup",
			nil,
		)

	case errors.Is(err, domain.ErrInvalidTOTPCode),
		errors.Is(err, domain.ErrTOTPCodeReused):

		response.Error(
			w,
			http.StatusBadRequest,
			"INVALID_TOTP_CODE",
			"Invalid or previously used authenticator code",
			nil,
		)

	case errors.Is(err, domain.ErrTOTPRateLimited):

		response.Error(
			w,
			http.StatusTooManyRequests,
			"TOTP_RATE_LIMITED",
			"Too many verification attempts",
			nil,
		)

	case errors.Is(err, domain.ErrInvalidRecoveryCode):

		response.Error(
			w,
			http.StatusBadRequest,
			"INVALID_RECOVERY_CODE",
			"Invalid or previously used recovery code",
			nil,
		)

	case errors.Is(err, domain.ErrInvalidSecondFactor):

		response.Error(
			w,
			http.StatusBadRequest,
			"INVALID_SECOND_FACTOR",
			"Provide either an authenticator code or a recovery code",
			nil,
		)

	default:
		writeAccountError(w, err)
	}
}

func (h *TOTPHandler) Disable(
	w http.ResponseWriter,
	r *http.Request,
) {

	w.Header().Set(
		"Cache-Control",
		"no-store",
	)

	userID, ok := security.UserIDFromContext(
		r.Context(),
	)

	if !ok {
		writeProfileUnauthorized(w)
		return
	}

	var request dto.TOTPDisableRequest

	if err := decodeAccountRequest(
		w,
		r,
		&request,
	); err != nil {

		writeInvalidAccountRequest(w)
		return
	}

	err := h.service.Disable(
		r.Context(),
		userID,
		request.CurrentPassword,
		domain.SecondFactor{
			TOTPCode:     request.Code,
			RecoveryCode: request.RecoveryCode,
		},
	)

	if err != nil {
		writeTOTPError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *TOTPHandler) RegenerateRecoveryCodes(
	w http.ResponseWriter,
	r *http.Request,
) {

	w.Header().Set(
		"Cache-Control",
		"no-store",
	)

	userID, ok := security.UserIDFromContext(
		r.Context(),
	)

	if !ok || userID <= 0 {
		writeProfileUnauthorized(w)
		return
	}

	var request dto.RegenerateRecoveryCodesRequest

	if err := decodeAccountRequest(
		w,
		r,
		&request,
	); err != nil {

		writeInvalidAccountRequest(w)
		return
	}

	codes, err := h.service.RegenerateRecoveryCodes(
		r.Context(),
		userID,
		request.CurrentPassword,
		request.TOTPCode,
	)

	if err != nil {
		writeTOTPError(w, err)
		return
	}

	response.Success(
		w,
		http.StatusOK,
		dto.RecoveryCodesResponse{
			RecoveryCodes: codes,
		},
	)
}

func (h *TOTPHandler) CountRecoveryCodes(
	w http.ResponseWriter,
	r *http.Request,
) {

	w.Header().Set(
		"Cache-Control",
		"no-store",
	)

	userID, ok := security.UserIDFromContext(
		r.Context(),
	)

	if !ok || userID <= 0 {
		writeProfileUnauthorized(w)
		return
	}

	count, err := h.service.CountRecoveryCodes(
		r.Context(),
		userID,
	)

	if err != nil {
		writeTOTPError(w, err)
		return
	}

	response.Success(
		w,
		http.StatusOK,
		dto.RecoveryCodeStatusResponse{
			Remaining: count,
		},
	)
}
