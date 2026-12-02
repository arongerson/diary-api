package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/dto"
	"diary-api/internal/modules/diary/service"
	"diary-api/internal/platform/response"
)

type EntryService interface {
	Create(
		ctx context.Context,
		userID int64,
		diaryID int64,
		input service.CreateEntryInput,
	) (*domain.DiaryEntry, error)
}

type EntryHandler struct {
	service EntryService
}

func NewEntryHandler(
	service EntryService,
) *EntryHandler {
	return &EntryHandler{
		service: service,
	}
}

func (h *EntryHandler) Create(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	// Reuse the authenticated user and diary ID
	// extraction helper from Phase 3.3.
	userID, diaryID, ok := mutationRequestIDs(w, r)

	if !ok {
		return
	}

	r.Body = http.MaxBytesReader(
		w,
		r.Body,
		512*1024,
	)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var request *dto.CreateEntryRequest

	if err := decoder.Decode(&request); err != nil {
		writeMutationDecodeError(w, err)
		return
	}

	if err := decoder.Decode(new(any)); err != io.EOF {
		writeMutationDecodeError(w, err)
		return
	}

	if request == nil {
		writeMutationDecodeError(w, nil)
		return
	}

	if request.Description == nil {
		writeEntryError(
			w,
			domain.ErrInvalidEntryDescription,
		)
		return
	}

	if request.IsPrivate.Null {
		response.Error(
			w,
			http.StatusBadRequest,
			"VALIDATION_ERROR",
			"isPrivate cannot be null",
			map[string]string{
				"isPrivate": "not_null",
			},
		)
		return
	}

	var location *domain.Location

	if request.Location != nil {
		if request.Location.Latitude == nil ||
			request.Location.Longitude == nil {
			writeEntryError(
				w,
				domain.ErrInvalidLocation,
			)
			return
		}

		location = &domain.Location{
			Latitude:  *request.Location.Latitude,
			Longitude: *request.Location.Longitude,
		}
	}

	keyValues := make(
		map[string]string,
		len(request.KeyValues),
	)

	for key, value := range request.KeyValues {
		if value == nil {
			writeEntryError(
				w,
				domain.ErrInvalidKeyValues,
			)
			return
		}

		keyValues[key] = *value
	}

	var isPrivate *bool

	if request.IsPrivate.Present {
		isPrivate = &request.IsPrivate.Value
	}

	entry, err := h.service.Create(
		r.Context(),
		userID,
		diaryID,
		service.CreateEntryInput{
			Title:       request.Title,
			Description: *request.Description,
			OccurredAt:  request.OccurredAt,
			Location:    location,
			KeyValues:   keyValues,
			IsPrivate:   isPrivate,
		},
	)

	if err != nil {
		writeEntryError(w, err)
		return
	}

	response.Success(
		w,
		http.StatusCreated,
		toEntryResponse(entry),
	)
}

func toEntryResponse(
	entry *domain.DiaryEntry,
) dto.EntryResponse {
	var location *dto.EntryLocationResponse

	if entry.Location != nil {
		location = &dto.EntryLocationResponse{
			Latitude:  entry.Location.Latitude,
			Longitude: entry.Location.Longitude,
		}
	}

	keyValues := entry.KeyValues

	if keyValues == nil {
		keyValues = map[string]string{}
	}

	return dto.EntryResponse{
		ID:          entry.ID,
		DiaryID:     entry.DiaryID,
		OwnerID:     entry.OwnerID,
		Title:       entry.Title,
		Description: entry.Description,
		OccurredAt:  entry.OccurredAt,
		Location:    location,
		KeyValues:   keyValues,
		IsPrivate:   entry.IsPrivate,
		Version:     entry.Version,
		UpdatedBy:   entry.UpdatedBy,
		CreatedAt:   entry.CreatedAt,
		UpdatedAt:   entry.UpdatedAt,
	}
}

func writeEntryError(
	w http.ResponseWriter,
	err error,
) {
	var field string
	var message string

	switch {
	case errors.Is(err, domain.ErrInvalidEntryTitle):
		field = "title"
		message = "Title must contain 1 to 100 characters"

	case errors.Is(
		err,
		domain.ErrInvalidEntryDescription,
	):
		field = "description"
		message = "Description is required and must not exceed 10000 characters"

	case errors.Is(err, domain.ErrInvalidOccurredAt):
		field = "occurredAt"
		message = "A valid event timestamp is required"

	case errors.Is(err, domain.ErrInvalidLocation):
		field = "location"
		message = "Valid latitude and longitude are required"

	case errors.Is(err, domain.ErrInvalidKeyValues):
		field = "keyValues"
		message = "Invalid entry metadata"

	case errors.Is(err, domain.ErrInvalidEntryID):
		response.Error(
			w,
			http.StatusBadRequest,
			"INVALID_ENTRY_ID",
			"Invalid diary entry ID",
			nil,
		)
		return

	case errors.Is(err, domain.ErrInvalidEntryPagination):
		response.Error(
			w,
			http.StatusBadRequest,
			"INVALID_PAGINATION",
			"Invalid page number or page size",
			nil,
		)
		return

	case errors.Is(err, domain.ErrInvalidEntryDateRange):
		response.Error(
			w,
			http.StatusBadRequest,
			"INVALID_DATE_RANGE",
			"Invalid event date range",
			nil,
		)
		return

	case errors.Is(err, domain.ErrEntryNotFound):
		response.Error(
			w,
			http.StatusNotFound,
			"ENTRY_NOT_FOUND",
			"Diary entry not found",
			nil,
		)
		return

	case errors.Is(err, domain.ErrDiaryNotFound),
		errors.Is(err, domain.ErrInvalidDiaryID),
		errors.Is(err, domain.ErrInvalidOwner):

		writeDiaryReadError(w, err)
		return

	case errors.Is(err, domain.ErrInvalidEntryUpdate):
		response.Error(
			w,
			http.StatusBadRequest,
			"VALIDATION_ERROR",
			"Invalid diary entry update",
			nil,
		)
		return

	case errors.Is(err, domain.ErrEntryCreateForbidden):
		response.Error(
			w,
			http.StatusForbidden,
			"ENTRY_CREATE_FORBIDDEN",
			"You cannot create entries in this diary",
			nil,
		)
		return

	case errors.Is(err, domain.ErrEntryUpdateForbidden):
		response.Error(
			w,
			http.StatusForbidden,
			"ENTRY_UPDATE_FORBIDDEN",
			"You cannot perform this entry update",
			nil,
		)
		return

	case errors.Is(err, domain.ErrEntryVersionConflict):
		response.Error(
			w,
			http.StatusConflict,
			"ENTRY_VERSION_CONFLICT",
			"The entry has changed. Reload it before retrying.",
			nil,
		)
		return

	case errors.Is(err, domain.ErrInvalidEntryDelete):
		response.Error(
			w,
			http.StatusBadRequest,
			"VALIDATION_ERROR",
			"A valid entry version is required",
			nil,
		)
		return

	case errors.Is(err, domain.ErrEntryDeleteForbidden):
		response.Error(
			w,
			http.StatusForbidden,
			"ENTRY_DELETE_FORBIDDEN",
			"You cannot delete this diary entry",
			nil,
		)
		return

	default:
		slog.Error(
			"diary entry operation failed",
			"error",
			err,
		)

		response.Error(
			w,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"An unexpected error occurred",
			nil,
		)
		return
	}

	response.Error(
		w,
		http.StatusBadRequest,
		"VALIDATION_ERROR",
		message,
		map[string]string{
			field: "invalid",
		},
	)
}
