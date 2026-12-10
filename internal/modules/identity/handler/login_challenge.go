package handler

import (
	"errors"
	"net/http"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/modules/identity/dto"
	"diary-api/internal/modules/identity/service"
	"diary-api/internal/platform/response"
)

type LoginChallengeHandler struct {
	service *service.LoginChallengeService
}

func NewLoginChallengeHandler(
	service *service.LoginChallengeService,
) *LoginChallengeHandler {

	return &LoginChallengeHandler{
		service: service,
	}
}

func (h *LoginChallengeHandler) Verify(
	w http.ResponseWriter,
	r *http.Request,
) {

	w.Header().Set("Cache-Control", "no-store")

	var request dto.VerifyLoginChallengeRequest

	if err := decodeAccountRequest(
		w,
		r,
		&request,
	); err != nil {

		writeInvalidAccountRequest(w)
		return
	}

	userAgent, ipAddress := sessionMetadata(r)

	result, err := h.service.Verify(
		r.Context(),
		request.ChallengeToken,
		domain.SecondFactor{
			TOTPCode:     request.Code,
			RecoveryCode: request.RecoveryCode,
		},
		userAgent,
		ipAddress,
	)

	if err != nil {

		if errors.Is(
			err,
			domain.ErrInvalidLoginChallenge,
		) {

			response.Error(
				w,
				http.StatusUnauthorized,
				"INVALID_LOGIN_CHALLENGE",
				"Invalid or expired login challenge",
				nil,
			)

			return
		}

		writeTOTPError(w, err)
		return
	}

	response.Success(
		w,
		http.StatusOK,
		dto.LoginResponse{
			AccessToken: result.AccessToken,
			RefreshToken: deliverRefreshToken(
				w,
				r,
				result.RefreshToken,
			),
			TokenType: "Bearer",
			ExpiresIn: result.ExpiresIn,
			User: dto.UserResponse{
				ID:          result.User.ID,
				Username:    result.User.Username,
				Email:       result.User.Email,
				PhoneNumber: result.User.PhoneNumber,
			},
		},
	)
}
