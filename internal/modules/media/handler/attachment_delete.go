package handler

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"diary-api/internal/modules/media/domain"
	"diary-api/internal/modules/media/service"
)

type AttachmentDeleteHandler struct {
	service *service.AttachmentDeleteService
}

func NewAttachmentDeleteHandler(
	deleteService *service.AttachmentDeleteService,
) *AttachmentDeleteHandler {

	return &AttachmentDeleteHandler{
		service: deleteService,
	}
}

func (h *AttachmentDeleteHandler) Delete(
	w http.ResponseWriter,
	r *http.Request,
) {

	w.Header().Set("Cache-Control", "no-store")

	actorID, diaryID, entryID, err :=
		parseAttachmentReadIDs(r)

	if err != nil {
		writeAttachmentReadError(w, err)
		return
	}

	attachmentID, err := strconv.ParseInt(
		chi.URLParam(r, "attachmentId"),
		10,
		64,
	)

	if err != nil || attachmentID <= 0 {

		writeAttachmentReadError(
			w,
			domain.ErrInvalidAttachmentID,
		)

		return
	}

	err = h.service.Delete(
		r.Context(),
		actorID,
		diaryID,
		entryID,
		attachmentID,
	)

	if err != nil {
		writeAttachmentReadError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
