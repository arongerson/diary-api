package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/modules/identity/dto"
	"diary-api/internal/modules/identity/service"
	"diary-api/internal/platform/response"
	"diary-api/internal/platform/security"
)

type AccountHandler struct {
	service *service.AccountService
}

func NewAccountHandler(
	accountService *service.AccountService,
) *AccountHandler {

	return &AccountHandler{
		service: accountService,
	}
}

func (h *AccountHandler) UpdateProfile(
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

	var request dto.UpdateProfileRequest

	if err := decodeAccountRequest(
		w,
		r,
		&request,
	); err != nil {

		writeInvalidAccountRequest(w)
		return
	}

	var changes domain.ProfileChanges

	if request.Email != nil {

		var email *string

		if err := json.Unmarshal(
			request.Email,
			&email,
		); err != nil || email == nil {

			writeInvalidAccountRequest(w)
			return
		}

		changes.Email = email
	}

	if request.PhoneNumber != nil {

		changes.PhoneNumberPresent = true

		if err := json.Unmarshal(
			request.PhoneNumber,
			&changes.PhoneNumber,
		); err != nil {

			writeInvalidAccountRequest(w)
			return
		}
	}

	user, err := h.service.UpdateProfile(
		domain.WithTOTPCode(
			r.Context(),
			request.TOTPCode,
		),
		userID,
		service.UpdateProfileInput{
			Changes:         changes,
			CurrentPassword: request.CurrentPassword,
		},
	)

	if err != nil {
		writeAccountError(w, err)
		return
	}

	profile := dto.ProfileResponse{
		ID:               user.ID,
		Username:         user.Username,
		Email:            user.Email,
		PhoneNumber:      user.PhoneNumber,
		EmailVerified:    user.EmailVerified,
		PhoneVerified:    user.PhoneVerified,
		TwoFactorEnabled: user.TwoFactorEnabled,
		LastLoginAt:      user.LastLoginAt,
		CreatedAt:        user.CreatedAt,
		UpdatedAt:        user.UpdatedAt,
	}

	response.Success(
		w,
		http.StatusOK,
		profile,
	)
}

func (h *AccountHandler) DeleteAccount(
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

	var request dto.DeleteAccountRequest

	if err := decodeAccountRequest(
		w,
		r,
		&request,
	); err != nil {

		writeInvalidAccountRequest(w)
		return
	}

	err := h.service.DeleteAccount(
		domain.WithTOTPCode(
			r.Context(),
			request.TOTPCode,
		),
		userID,
		request.CurrentPassword,
	)

	if err != nil {
		writeAccountError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func decodeAccountRequest(
	w http.ResponseWriter,
	r *http.Request,
	target any,
) error {

	r.Body = http.MaxBytesReader(
		w,
		r.Body,
		16*1024,
	)

	defer r.Body.Close()

	decoder := json.NewDecoder(r.Body)

	decoder.DisallowUnknownFields()

	if err := decoder.Decode(target); err != nil {
		return err
	}

	var extra any

	if err := decoder.Decode(&extra); err != io.EOF {
		return errors.New(
			"request must contain one JSON object",
		)
	}

	return nil
}

func writeInvalidAccountRequest(
	w http.ResponseWriter,
) {

	response.Error(
		w,
		http.StatusBadRequest,
		"INVALID_REQUEST",
		"Invalid account request",
		nil,
	)
}

func writeAccountError(
	w http.ResponseWriter,
	err error,
) {
	if writePasswordBusy(w, err) {
		return
	}

	switch {

	case errors.Is(err, domain.ErrUserNotFound),
		errors.Is(err, domain.ErrAccountLocked),
		errors.Is(err, domain.ErrInvalidCredentials):

		writeProfileUnauthorized(w)

	case errors.Is(
		err,
		domain.ErrInvalidProfileUpdate,
	):

		response.Error(
			w,
			http.StatusBadRequest,
			"INVALID_PROFILE_UPDATE",
			"Invalid profile fields or no changes requested",
			nil,
		)

	case errors.Is(
		err,
		domain.ErrCurrentPasswordRequired,
	):

		response.Error(
			w,
			http.StatusBadRequest,
			"CURRENT_PASSWORD_REQUIRED",
			"Current password is required",
			nil,
		)

	case errors.Is(
		err,
		domain.ErrIncorrectCurrentPassword,
	):

		response.Error(
			w,
			http.StatusForbidden,
			"INCORRECT_CURRENT_PASSWORD",
			"Current password is incorrect",
			nil,
		)

	case errors.Is(
		err,
		domain.ErrUserAlreadyExists,
	):

		response.Error(
			w,
			http.StatusConflict,
			"EMAIL_ALREADY_EXISTS",
			"Email address is already registered",
			nil,
		)

	case errors.Is(
		err,
		domain.ErrAccountChanged,
	):

		response.Error(
			w,
			http.StatusConflict,
			"ACCOUNT_CHANGED",
			"Account changed during the operation; retry",
			nil,
		)

	case errors.Is(err, domain.ErrTOTPRequired):

		response.Error(
			w,
			http.StatusForbidden,
			"TOTP_REQUIRED",
			"An authenticator code is required",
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
			"Too many failed verification attempts",
			nil,
		)

	case errors.Is(err, domain.ErrTOTPNotEnabled):

		response.Error(
			w,
			http.StatusConflict,
			"TOTP_NOT_ENABLED",
			"Two-factor authentication is not enabled",
			nil,
		)

	default:

		slog.Error(
			"account operation failed",
			"error", err,
		)

		response.Error(
			w,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"An unexpected error occurred",
			nil,
		)
	}
}
