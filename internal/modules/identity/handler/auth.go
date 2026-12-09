package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"strings"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/modules/identity/dto"
	"diary-api/internal/modules/identity/service"
	"diary-api/internal/platform/response"

	"github.com/go-playground/validator/v10"
)

type AuthService interface {
	Register(
		ctx context.Context,
		input service.RegisterInput,
	) (*domain.User, error)
}

type AuthHandler struct {
	service   AuthService
	validator *validator.Validate
}

func NewAuthHandler(svc AuthService) *AuthHandler {
	validate := validator.New()

	validate.RegisterTagNameFunc(
		func(field reflect.StructField) string {
			return strings.SplitN(
				field.Tag.Get("json"), ",", 2,
			)[0]
		},
	)

	return &AuthHandler{
		service:   svc,
		validator: validate,
	}
}

func (h *AuthHandler) Register(
	w http.ResponseWriter,
	r *http.Request,
) {
	r.Body = http.MaxBytesReader(
		w,
		r.Body,
		16*1024,
	)

	var req dto.RegisterRequest

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&req); err != nil {
		writeDecodeError(w, err)
		return
	}

	// Reject multiple JSON objects in one request.
	if err := decoder.Decode(new(any)); err != io.EOF {
		writeDecodeError(w, err)
		return
	}

	req.Username = strings.TrimSpace(req.Username)
	req.Email = strings.TrimSpace(req.Email)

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

	user, err := h.service.Register(
		r.Context(),
		service.RegisterInput{
			Username:    req.Username,
			Password:    req.Password,
			Email:       req.Email,
			PhoneNumber: req.PhoneNumber,
		},
	)

	if err != nil {
		if writePasswordBusy(w, err) {
			return
		}
		if errors.Is(err, domain.ErrUserAlreadyExists) {
			response.Error(
				w,
				http.StatusConflict,
				"USER_ALREADY_EXISTS",
				"Username or email already exists",
				nil,
			)
			return
		}

		slog.Error("registration failed", "error", err)

		response.Error(
			w,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"An unexpected error occurred",
			nil,
		)

		return
	}

	response.Success(
		w,
		http.StatusCreated,
		dto.UserResponse{
			ID:          user.ID,
			Username:    user.Username,
			Email:       user.Email,
			PhoneNumber: user.PhoneNumber,
		},
	)
}

func writeDecodeError(w http.ResponseWriter, err error) {
	var sizeError *http.MaxBytesError

	if errors.As(err, &sizeError) {
		response.Error(
			w,
			http.StatusRequestEntityTooLarge,
			"REQUEST_TOO_LARGE",
			"Request body exceeds the allowed size",
			nil,
		)
		return
	}

	response.Error(
		w,
		http.StatusBadRequest,
		"INVALID_JSON",
		"Invalid request body",
		nil,
	)
}
