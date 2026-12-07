package media

import (
	"database/sql"
	"diary-api/internal/platform/middleware"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"diary-api/internal/modules/media/domain"
	"diary-api/internal/modules/media/handler"
	"diary-api/internal/modules/media/repository"
	"diary-api/internal/modules/media/service"
	"diary-api/internal/platform/storage"
)

type Module struct {
	uploadHandler *handler.UploadHandler
	readHandler   *handler.AttachmentReadHandler
	deleteHandler *handler.AttachmentDeleteHandler
	authenticate  func(http.Handler) http.Handler
}

func NewModule(
	db *sql.DB,
	store storage.Storage,
	limits domain.AttachmentLimits,
	authenticate func(http.Handler) http.Handler,
) *Module {

	attachmentRepository :=
		repository.NewAttachmentRepository(db)

	uploadService := service.NewUploadService(
		attachmentRepository,
		store,
		limits,
	)

	uploadHandler := handler.NewUploadHandler(
		uploadService,
		limits,
	)

	readService := service.NewAttachmentReadService(
		attachmentRepository,
		store,
	)

	readHandler := handler.NewAttachmentReadHandler(
		readService,
	)

	deleteService := service.NewAttachmentDeleteService(
		attachmentRepository,
		store,
	)

	deleteHandler := handler.NewAttachmentDeleteHandler(
		deleteService,
	)

	return &Module{
		uploadHandler: uploadHandler,
		readHandler:   readHandler,
		deleteHandler: deleteHandler,
		authenticate:  authenticate,
	}
}

func (m *Module) RegisterRoutes(
	router chi.Router,
) {

	router.With(m.authenticate, middleware.NewRateLimiter(20, time.Minute, 20000).Middleware(true)).Post(
		"/diaries/{id}/entries/{entryId}/attachments",
		m.uploadHandler.Upload,
	)

	router.With(m.authenticate).Get(
		"/diaries/{id}/entries/{entryId}/attachments",
		m.readHandler.List,
	)

	router.With(m.authenticate).Get(
		"/diaries/{id}/entries/{entryId}/attachments/{attachmentId}/content",
		m.readHandler.Content,
	)

	router.With(m.authenticate).Head(
		"/diaries/{id}/entries/{entryId}/attachments/{attachmentId}/content",
		m.readHandler.Content,
	)

	router.With(m.authenticate).Get(
		"/diaries/{id}/entries/{entryId}/attachments/{attachmentId}/download",
		m.readHandler.Download,
	)

	router.With(m.authenticate).Delete(
		"/diaries/{id}/entries/{entryId}/attachments/{attachmentId}",
		m.deleteHandler.Delete,
	)
}
