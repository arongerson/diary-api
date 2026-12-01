package handler

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"diary-api/internal/modules/diary/domain"

	"github.com/go-chi/chi/v5"
)

type EntryDeleteService interface {
	Delete(
		ctx context.Context,
		userID int64,
		diaryID int64,
		entryID int64,
		expectedVersion int64,
	) error
}

type EntryDeleteHandler struct {
	service EntryDeleteService
}

func NewEntryDeleteHandler(
	service EntryDeleteService,
) *EntryDeleteHandler {
	return &EntryDeleteHandler{
		service: service,
	}
}

func (h *EntryDeleteHandler) Delete(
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
		writeEntryError(
			w,
			domain.ErrInvalidEntryID,
		)

		return
	}

	expectedVersion, err :=
		parseEntryDeleteVersion(r.URL.RawQuery)

	if err != nil {
		writeEntryError(w, err)
		return
	}

	err = h.service.Delete(
		r.Context(),
		userID,
		diaryID,
		entryID,
		expectedVersion,
	)

	if err != nil {
		writeEntryError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func parseEntryDeleteVersion(
	rawQuery string,
) (int64, error) {

	query, err := url.ParseQuery(rawQuery)

	if err != nil {
		return 0, domain.ErrInvalidEntryDelete
	}

	versions := query["version"]

	if len(versions) != 1 {
		return 0, domain.ErrInvalidEntryDelete
	}

	version, err := strconv.ParseInt(
		versions[0],
		10,
		64,
	)

	if err != nil || version <= 0 {
		return 0, domain.ErrInvalidEntryDelete
	}

	return version, nil
}
