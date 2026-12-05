package handler

import (
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"diary-api/internal/modules/media/domain"
	"diary-api/internal/modules/media/dto"
	"diary-api/internal/modules/media/service"
	"diary-api/internal/platform/response"
	"diary-api/internal/platform/security"
)

type AttachmentReadHandler struct {
	service *service.AttachmentReadService
}

func NewAttachmentReadHandler(
	readService *service.AttachmentReadService,
) *AttachmentReadHandler {

	return &AttachmentReadHandler{
		service: readService,
	}
}

func (h *AttachmentReadHandler) List(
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

	attachments, err := h.service.List(
		r.Context(),
		actorID,
		diaryID,
		entryID,
	)

	if err != nil {
		writeAttachmentReadError(w, err)
		return
	}

	items := make(
		[]dto.AttachmentResponse,
		0,
		len(attachments),
	)

	for _, attachment := range attachments {

		items = append(
			items,
			toAttachmentResponse(attachment),
		)
	}

	response.Success(
		w,
		http.StatusOK,
		items,
	)
}

func (h *AttachmentReadHandler) Content(
	w http.ResponseWriter,
	r *http.Request,
) {

	h.serveAttachment(w, r, false)
}

func (h *AttachmentReadHandler) Download(
	w http.ResponseWriter,
	r *http.Request,
) {

	h.serveAttachment(w, r, true)
}

func (h *AttachmentReadHandler) serveAttachment(
	w http.ResponseWriter,
	r *http.Request,
	download bool,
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

	content, err := h.service.Open(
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

	defer content.File.Close()

	attachment := content.Attachment

	disposition := "inline"

	// PDFs are downloaded by default until we have
	// an isolated PDF viewing environment.
	if download ||
		attachment.MediaType == domain.MediaTypeDocument {

		disposition = "attachment"
	}

	contentDisposition := mime.FormatMediaType(
		disposition,
		map[string]string{
			"filename": attachment.OriginalFilename,
		},
	)

	if contentDisposition == "" {
		contentDisposition = "attachment"
	}

	w.Header().Set(
		"Content-Type",
		attachment.ContentType,
	)

	w.Header().Set(
		"Content-Disposition",
		contentDisposition,
	)

	w.Header().Set(
		"X-Content-Type-Options",
		"nosniff",
	)

	w.Header().Set(
		"Content-Security-Policy",
		"default-src 'none'; sandbox",
	)

	w.Header().Set(
		"Cross-Origin-Resource-Policy",
		"same-origin",
	)

	http.ServeContent(
		w,
		r,
		attachment.OriginalFilename,
		attachment.CreatedAt,
		content.File,
	)
}

func parseAttachmentReadIDs(
	r *http.Request,
) (int64, int64, int64, error) {

	actorID, ok := security.UserIDFromContext(
		r.Context(),
	)

	if !ok || actorID <= 0 {
		return 0, 0, 0, domain.ErrInvalidActor
	}

	diaryID, err := strconv.ParseInt(
		chi.URLParam(r, "id"),
		10,
		64,
	)

	if err != nil || diaryID <= 0 {
		return 0, 0, 0, domain.ErrInvalidDiaryID
	}

	entryID, err := strconv.ParseInt(
		chi.URLParam(r, "entryId"),
		10,
		64,
	)

	if err != nil || entryID <= 0 {
		return 0, 0, 0, domain.ErrInvalidEntryID
	}

	return actorID, diaryID, entryID, nil
}

func writeAttachmentReadError(
	w http.ResponseWriter,
	err error,
) {

	status := http.StatusBadRequest

	var code string
	var message string

	switch {

	case errors.Is(err, domain.ErrInvalidActor):

		status = http.StatusUnauthorized
		code = "UNAUTHORIZED"
		message = "Authentication required"

	case errors.Is(err, domain.ErrInvalidDiaryID):

		code = "INVALID_DIARY_ID"
		message = "Invalid diary ID"

	case errors.Is(err, domain.ErrInvalidEntryID):

		code = "INVALID_ENTRY_ID"
		message = "Invalid entry ID"

	case errors.Is(err, domain.ErrInvalidAttachmentID):

		code = "INVALID_ATTACHMENT_ID"
		message = "Invalid attachment ID"

	case errors.Is(err, domain.ErrEntryNotFound):

		status = http.StatusNotFound
		code = "ENTRY_NOT_FOUND"
		message = "Diary entry not found"

	case errors.Is(err, domain.ErrAttachmentNotFound):

		status = http.StatusNotFound
		code = "ATTACHMENT_NOT_FOUND"
		message = "Attachment not found"

	case errors.Is(err, domain.ErrAttachmentForbidden):

		status = http.StatusForbidden
		code = "ATTACHMENT_FORBIDDEN"
		message = "Attachment access is not permitted"

	default:

		status = http.StatusInternalServerError
		code = "INTERNAL_ERROR"
		message = "Unable to process attachment"

		slog.Error("attachment operation failed")
	}

	response.Error(
		w,
		status,
		code,
		message,
		nil,
	)
}
