package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"reflect"
	"strings"
	"unicode/utf8"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/modules/identity/dto"
	"diary-api/internal/modules/identity/service"
	"diary-api/internal/platform/response"

	"github.com/go-playground/validator/v10"
)

type LoginService interface {
	Login(
		ctx context.Context,
		input service.LoginInput,
	) (*service.LoginResult, error)
}

type LoginHandler struct {
	service   LoginService
	validator *validator.Validate
}

func NewLoginHandler(svc LoginService) *LoginHandler {
	validate := validator.New()

	validate.RegisterTagNameFunc(
		func(field reflect.StructField) string {
			return strings.SplitN(
				field.Tag.Get("json"), ",", 2,
			)[0]
		},
	)

	return &LoginHandler{
		service:   svc,
		validator: validate,
	}
}

func (h *LoginHandler) Login(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	r.Body = http.MaxBytesReader(
		w,
		r.Body,
		16*1024,
	)

	var req dto.LoginRequest

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&req); err != nil {
		writeDecodeError(w, err)
		return
	}

	if err := decoder.Decode(new(any)); err != io.EOF {
		writeDecodeError(w, err)
		return
	}

	req.Identifier = strings.TrimSpace(req.Identifier)

	if err := h.validator.Struct(req); err != nil {
		details := make(map[string]string)

		var validationErrors validator.ValidationErrors

		if errors.As(err, &validationErrors) {
			for _, field := range validationErrors {
				details[field.Field()] = field.Tag()
			}
		}

		response.Error(
			w,
			http.StatusBadRequest,
			"VALIDATION_ERROR",
			"Request validation failed",
			details,
		)

		return
	}

	userAgent, ipAddress := sessionMetadata(r)

	result, err := h.service.Login(
		r.Context(),
		service.LoginInput{
			Identifier: req.Identifier,
			Password:   req.Password,
			UserAgent:  userAgent,
			IPAddress:  ipAddress,
		},
	)

	if err != nil {
		if writePasswordBusy(w, err) {
			return
		}
		switch {
		case errors.Is(err, domain.ErrInvalidCredentials):
			w.Header().Set("WWW-Authenticate", `Bearer realm="diary-api"`)

			response.Error(
				w,
				http.StatusUnauthorized,
				"INVALID_CREDENTIALS",
				"Invalid credentials or unavailable account",
				nil,
			)

		case errors.Is(err, domain.ErrTwoFactorRequired):
			response.Error(
				w,
				http.StatusForbidden,
				"TWO_FACTOR_REQUIRED",
				"Two-factor authentication is required",
				nil,
			)

		case errors.Is(err, domain.ErrTOTPRateLimited):

			response.Error(
				w,
				http.StatusTooManyRequests,
				"TOTP_RATE_LIMITED",
				"Too many authentication attempts",
				nil,
			)

		default:
			slog.Error("login failed", "error", err)

			response.Error(
				w,
				http.StatusInternalServerError,
				"INTERNAL_ERROR",
				"An unexpected error occurred",
				nil,
			)
		}

		return
	}

	if result.TwoFactorRequired {

		response.Success(
			w,
			http.StatusAccepted,
			dto.LoginChallengeResponse{
				TwoFactorRequired: true,
				ChallengeToken:    result.ChallengeToken,
				ExpiresIn:         result.ExpiresIn,
			},
		)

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

func sessionMetadata(
	r *http.Request,
) (*string, *string) {
	var userAgent *string
	var ipAddress *string

	agent := strings.ToValidUTF8(
		r.UserAgent(),
		"",
	)

	if utf8.RuneCountInString(agent) > 512 {
		agent = string([]rune(agent)[:512])
	}

	if agent != "" {
		userAgent = &agent
	}

	host, _, err := net.SplitHostPort(r.RemoteAddr)

	if err == nil {
		if ip := net.ParseIP(host); ip != nil {
			normalized := ip.String()
			ipAddress = &normalized
		}
	}

	return userAgent, ipAddress
}
