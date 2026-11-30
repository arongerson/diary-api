package diary

import (
	"database/sql"
	"net/http"

	"diary-api/internal/modules/diary/handler"
	"diary-api/internal/modules/diary/repository"
	"diary-api/internal/modules/diary/service"

	"github.com/go-chi/chi/v5"
)

type Module struct {
	diaryHandler         *handler.DiaryHandler
	diaryReadHandler     *handler.DiaryReadHandler
	diaryMutationHandler *handler.DiaryMutationHandler
	entryHandler         *handler.EntryHandler
	entryReadHandler     *handler.EntryReadHandler
	entryUpdateHandler   *handler.EntryUpdateHandler
	authenticate         func(http.Handler) http.Handler
}

func NewModule(
	db *sql.DB,
	authenticate func(http.Handler) http.Handler,
) *Module {
	diaryRepository := repository.NewDiaryRepository(db)
	diaryService := service.NewDiaryService(diaryRepository)
	diaryReadService := service.NewDiaryReadService(diaryRepository)
	diaryMutationService := service.NewDiaryMutationService(diaryRepository)
	entryRepository := repository.NewEntryRepository(db)
	entryService := service.NewEntryService(entryRepository)
	entryReadService := service.NewEntryReadService(entryRepository)
	entryUpdateService := service.NewEntryUpdateService(entryRepository)

	return &Module{
		diaryHandler:         handler.NewDiaryHandler(diaryService),
		diaryReadHandler:     handler.NewDiaryReadHandler(diaryReadService),
		diaryMutationHandler: handler.NewDiaryMutationHandler(diaryMutationService),
		entryHandler:         handler.NewEntryHandler(entryService),
		entryReadHandler:     handler.NewEntryReadHandler(entryReadService),
		entryUpdateHandler:   handler.NewEntryUpdateHandler(entryUpdateService),
		authenticate:         authenticate,
	}
}

func (m *Module) RegisterRoutes(router chi.Router) {
	router.Route("/diaries", func(r chi.Router) {
		r.Use(m.authenticate)
		r.Post("/", m.diaryHandler.Create)
		r.Get("/", m.diaryReadHandler.List)
		r.Get("/{id}", m.diaryReadHandler.GetByID)
		r.Patch("/{id}", m.diaryMutationHandler.Update)
		r.Delete("/{id}", m.diaryMutationHandler.Delete)
		r.Post("/{id}/entries", m.entryHandler.Create)
		r.Get("/{id}/entries", m.entryReadHandler.List)
		r.Get("/{id}/entries/{entryId}", m.entryReadHandler.GetByID)
		r.Patch("/{id}/entries/{entryId}", m.entryUpdateHandler.Update)
	})
}
