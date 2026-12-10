package handler

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"diary-api/internal/modules/media/domain"
	"diary-api/internal/modules/media/dto"
	"diary-api/internal/modules/media/service"
	"diary-api/internal/platform/response"
	"diary-api/internal/platform/security"
	"diary-api/internal/platform/storage"
)

type UploadHandler struct {
	service      *service.UploadService
	maxBodyBytes int64
}

func NewUploadHandler(
	uploadService *service.UploadService,
	limits domain.AttachmentLimits,
) *UploadHandler {

	maxFileSize := max(
		limits.MaxPhotoSize,
		limits.MaxVideoSize,
		limits.MaxDocumentSize,
	)

	// Allow additional space for multipart headers.
	return &UploadHandler{
		service:      uploadService,
		maxBodyBytes: maxFileSize + domain.MiB,
	}
}

func (h *UploadHandler) Upload(
	w http.ResponseWriter,
	r *http.Request,
) {

	w.Header().Set("Cache-Control", "no-store")

	actorID, ok := security.UserIDFromContext(
		r.Context(),
	)

	if !ok || actorID <= 0 {
		response.Error(
			w,
			http.StatusUnauthorized,
			"UNAUTHORIZED",
			"Authentication required",
			nil,
		)

		return
	}

	diaryID, err := strconv.ParseInt(
		chi.URLParam(r, "id"),
		10,
		64,
	)

	if err != nil || diaryID <= 0 {
		writeUploadError(w, domain.ErrInvalidDiaryID)
		return
	}

	entryID, err := strconv.ParseInt(
		chi.URLParam(r, "entryId"),
		10,
		64,
	)

	if err != nil || entryID <= 0 {
		writeUploadError(w, domain.ErrInvalidEntryID)
		return
	}

	// Authorize before reading the uploaded content.
	if err := h.service.Authorize(
		r.Context(),
		actorID,
		diaryID,
		entryID,
	); err != nil {
		writeUploadError(w, err)
		return
	}

	if r.ContentLength > h.maxBodyBytes {
		writeUploadError(w, domain.ErrFileTooLarge)
		return
	}

	r.Body = http.MaxBytesReader(
		w,
		r.Body,
		h.maxBodyBytes,
	)

	defer r.Body.Close()

	reader, err := r.MultipartReader()

	if err != nil {
		response.Error(
			w,
			http.StatusBadRequest,
			"INVALID_MULTIPART",
			"Expected multipart/form-data",
			nil,
		)

		return
	}

	part, err := reader.NextPart()

	if err != nil {

		var maxBytesErr *http.MaxBytesError

		if errors.As(err, &maxBytesErr) {
			writeUploadError(w, domain.ErrFileTooLarge)
			return
		}

		response.Error(
			w,
			http.StatusBadRequest,
			"FILE_REQUIRED",
			"An attachment file is required",
			nil,
		)

		return
	}

	if part.FormName() != "file" ||
		part.FileName() == "" {

		response.Error(
			w,
			http.StatusBadRequest,
			"FILE_REQUIRED",
			"Expected a multipart file field named file",
			nil,
		)

		return
	}

	attachment, err := h.service.Upload(
		r.Context(),
		service.UploadInput{
			ActorID:  actorID,
			DiaryID:  diaryID,
			EntryID:  entryID,
			Filename: part.FileName(),
			Source: &singleFileReader{
				source: part,
				nextPart: func() error {
					_, err := reader.NextPart()
					return err
				},
			},
		},
	)

	if err != nil {
		writeUploadError(w, err)
		return
	}

	w.Header().Set(
		"Location",
		fmt.Sprintf(
			"/api/v1/diaries/%d/entries/%d/attachments/%d/content",
			diaryID,
			entryID,
			attachment.ID,
		),
	)

	response.Success(
		w,
		http.StatusCreated,
		toAttachmentResponse(attachment),
	)
}

// singleFileReader verifies that the request contains
// exactly one multipart part before reporting EOF.
type singleFileReader struct {
	source   io.Reader
	nextPart func() error
	finished bool
}

var errUnexpectedMultipartPart = errors.New(
	"unexpected additional multipart part",
)

func (r *singleFileReader) Read(
	p []byte,
) (int, error) {

	if r.finished {
		return 0, io.EOF
	}

	n, err := r.source.Read(p)

	if !errors.Is(err, io.EOF) {
		return n, err
	}

	r.finished = true

	nextErr := r.nextPart()

	switch {

	case errors.Is(nextErr, io.EOF):
		return n, io.EOF

	case nextErr == nil:
		return n, errUnexpectedMultipartPart

	default:
		return n, nextErr
	}
}

func toAttachmentResponse(
	attachment *domain.Attachment,
) dto.AttachmentResponse {

	return dto.AttachmentResponse{
		ID:               attachment.ID,
		EntryID:          attachment.EntryID,
		MediaType:        string(attachment.MediaType),
		OriginalFilename: attachment.OriginalFilename,
		ContentType:      attachment.ContentType,
		SizeBytes:        attachment.SizeBytes,
		SortOrder:        attachment.SortOrder,
		UploadedBy:       attachment.UploadedBy,
		CreatedAt:        attachment.CreatedAt,
	}
}

func writeUploadError(
	w http.ResponseWriter,
	err error,
) {

	status := http.StatusBadRequest

	var code string
	var message string
	var maxBytesErr *http.MaxBytesError

	switch {

	case errors.Is(err, storage.ErrMalwareDetected):
		status = http.StatusUnprocessableEntity
		code = "MALWARE_DETECTED"
		message = "Attachment rejected by security scan"
	case errors.Is(err, storage.ErrScannerUnavailable):
		status = http.StatusServiceUnavailable
		code = "SCANNER_UNAVAILABLE"
		message = "Attachment scanning temporarily unavailable"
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

	case errors.Is(err, domain.ErrEntryNotFound):
		status = http.StatusNotFound
		code = "ENTRY_NOT_FOUND"
		message = "Diary entry not found"

	case errors.Is(err, domain.ErrAttachmentForbidden):
		status = http.StatusForbidden
		code = "ATTACHMENT_UPLOAD_FORBIDDEN"
		message = "Attachment upload is not permitted"

	case errors.Is(err, domain.ErrInvalidFilename):
		code = "INVALID_FILENAME"
		message = "Invalid attachment filename"

	case errors.Is(err, domain.ErrUnsupportedMediaType):
		status = http.StatusUnsupportedMediaType
		code = "UNSUPPORTED_MEDIA_TYPE"
		message = "Unsupported attachment format"

	case errors.Is(err, domain.ErrInvalidFileContent):
		status = http.StatusUnsupportedMediaType
		code = "INVALID_FILE_CONTENT"
		message = "File content does not match its format"

	case errors.Is(err, domain.ErrInvalidFileSize):
		code = "INVALID_FILE_SIZE"
		message = "Attachment cannot be empty"

	case errors.Is(err, domain.ErrFileTooLarge),
		errors.As(err, &maxBytesErr):

		status = http.StatusRequestEntityTooLarge
		code = "FILE_TOO_LARGE"
		message = "Attachment exceeds the allowed size"

	case errors.Is(err, errUnexpectedMultipartPart),
		errors.Is(err, io.ErrUnexpectedEOF):

		code = "INVALID_MULTIPART"
		message = "Expected exactly one attachment file"

	default:
		status = http.StatusInternalServerError
		code = "INTERNAL_ERROR"
		message = "Unable to upload attachment"

		slog.Error("attachment upload failed")
	}

	response.Error(
		w,
		status,
		code,
		message,
		nil,
	)
}
