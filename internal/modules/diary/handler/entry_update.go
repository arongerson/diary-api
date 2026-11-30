package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/dto"
	"diary-api/internal/platform/response"

	"github.com/go-chi/chi/v5"
)

type EntryUpdateService interface {
	Update(
		ctx context.Context,
		userID int64,
		diaryID int64,
		entryID int64,
		input domain.UpdateEntryInput,
	) (*domain.DiaryEntry, error)
}

type EntryUpdateHandler struct {
	service EntryUpdateService
}

func NewEntryUpdateHandler(
	service EntryUpdateService,
) *EntryUpdateHandler {
	return &EntryUpdateHandler{
		service: service,
	}
}

func (h *EntryUpdateHandler) Update(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	userID, diaryID, ok := mutationRequestIDs(w, r)

	if !ok {
		return
	}

	entryID, err := strconv.ParseInt(
		chi.URLParam(r, "entryId"),
		10,
		64,
	)

	if err != nil || entryID <= 0 {
		writeEntryError(w, domain.ErrInvalidEntryID)
		return
	}

	r.Body = http.MaxBytesReader(
		w,
		r.Body,
		512*1024,
	)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var request dto.UpdateEntryRequest

	if err := decoder.Decode(&request); err != nil {
		writeEntryUpdateDecodeError(w, err)
		return
	}

	if err := decoder.Decode(new(any)); err != io.EOF {
		writeEntryUpdateDecodeError(w, err)
		return
	}

	input, err := parseEntryUpdateRequest(request)

	if err != nil {
		writeEntryError(w, err)
		return
	}

	entry, err := h.service.Update(
		r.Context(),
		userID,
		diaryID,
		entryID,
		input,
	)

	if err != nil {
		writeEntryError(w, err)
		return
	}

	response.Success(
		w,
		http.StatusOK,
		toEntryResponse(entry),
	)
}

func writeEntryUpdateDecodeError(
	w http.ResponseWriter,
	err error,
) {
	var maxBytesError *http.MaxBytesError

	if errors.As(err, &maxBytesError) {
		response.Error(
			w,
			http.StatusRequestEntityTooLarge,
			"REQUEST_TOO_LARGE",
			"Request body is too large",
			nil,
		)

		return
	}

	response.Error(
		w,
		http.StatusBadRequest,
		"INVALID_JSON",
		"Invalid JSON request body",
		nil,
	)
}

func parseEntryUpdateRequest(
	request dto.UpdateEntryRequest,
) (domain.UpdateEntryInput, error) {

	input := domain.UpdateEntryInput{
		Version: request.Version,
	}

	invalid := domain.ErrInvalidEntryUpdate

	var err error

	input.Title, err =
		decodeOptionalEntryField[string](request.Title)

	if err != nil {
		return input, invalid
	}

	input.Description, err =
		decodeOptionalEntryField[string](
			request.Description,
		)

	if err != nil {
		return input, invalid
	}

	input.OccurredAt, err =
		decodeOptionalEntryField[time.Time](
			request.OccurredAt,
		)

	if err != nil {
		return input, invalid
	}

	input.IsPrivate, err =
		decodeOptionalEntryField[bool](
			request.IsPrivate,
		)

	if err != nil {
		return input, invalid
	}

	if request.Location != nil {
		input.LocationProvided = true

		if !isEntryUpdateNull(request.Location) {
			var location dto.EntryUpdateLocationRequest

			decoder := json.NewDecoder(
				bytes.NewReader(request.Location),
			)

			decoder.DisallowUnknownFields()

			if err := decoder.Decode(&location); err != nil {
				return input, invalid
			}

			if location.Latitude == nil ||
				location.Longitude == nil {

				return input, invalid
			}

			input.Location = &domain.EntryLocationUpdate{
				Latitude:  *location.Latitude,
				Longitude: *location.Longitude,
			}
		}
	}

	if request.KeyValues != nil {
		if isEntryUpdateNull(request.KeyValues) {
			return input, invalid
		}

		// Pointers allow us to reject null metadata values.

		var values map[string]*string

		if err := json.Unmarshal(
			request.KeyValues,
			&values,
		); err != nil {

			return input, invalid
		}

		metadata := make(
			map[string]string,
			len(values),
		)

		for key, value := range values {
			if value == nil {
				return input, invalid
			}

			metadata[key] = *value
		}

		input.KeyValues = &metadata
	}

	return input, nil
}

func decodeOptionalEntryField[T any](
	raw json.RawMessage,
) (*T, error) {

	if raw == nil {
		return nil, nil
	}

	if isEntryUpdateNull(raw) {
		return nil, domain.ErrInvalidEntryUpdate
	}

	var value T

	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, domain.ErrInvalidEntryUpdate
	}

	return &value, nil
}

func isEntryUpdateNull(raw json.RawMessage) bool {
	return bytes.Equal(
		bytes.TrimSpace(raw),
		[]byte("null"),
	)
}
