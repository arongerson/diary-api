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
	diaryHandler          *handler.DiaryHandler
	diaryReadHandler      *handler.DiaryReadHandler
	diaryMutationHandler  *handler.DiaryMutationHandler
	diaryDiscoveryHandler *handler.DiaryDiscoveryHandler
	entryHandler          *handler.EntryHandler
	entryReadHandler      *handler.EntryReadHandler
	entryUpdateHandler    *handler.EntryUpdateHandler
	entryDeleteHandler    *handler.EntryDeleteHandler
	accessHandler         *handler.AccessHandler
	accessReadHandler     *handler.AccessReadHandler
	accessUpdateHandler   *handler.AccessUpdateHandler
	accessRevokeHandler   *handler.AccessRevokeHandler
	entrySearchHandler    *handler.EntrySearchHandler
	statisticsHandler     *handler.StatisticsHandler
	authenticate          func(http.Handler) http.Handler
}

func NewModule(
	db *sql.DB,
	authenticate func(http.Handler) http.Handler,
) *Module {

	// Repositories
	diaryRepository := repository.NewDiaryRepository(db)
	accessRepository := repository.NewAccessRepository(db)
	entryRepository := repository.NewEntryRepository(db)

	// Diary services
	diaryService := service.NewDiaryService(diaryRepository)
	diaryReadService := service.NewDiaryReadService(diaryRepository)
	diaryMutationService := service.NewDiaryMutationService(diaryRepository)
	diaryDiscoveryService := service.NewDiaryDiscoveryService(diaryRepository)

	// Entry services
	entryService := service.NewEntryService(entryRepository)
	entryReadService := service.NewEntryReadService(entryRepository)
	entryUpdateService := service.NewEntryUpdateService(entryRepository)
	entryDeleteService := service.NewEntryDeleteService(entryRepository)

	// Access services
	accessService := service.NewAccessService(accessRepository)
	accessReadService := service.NewAccessReadService(accessRepository)
	accessUpdateService := service.NewAccessUpdateService(accessRepository)
	accessRevokeService := service.NewAccessRevokeService(accessRepository)

	entrySearchRepository := repository.NewEntrySearchRepository(db)
	entrySearchService := service.NewEntrySearchService(entrySearchRepository)
	entrySearchHandler := handler.NewEntrySearchHandler(entrySearchService)

	statisticsRepository := repository.NewStatisticsRepository(db)
	statisticsService := service.NewStatisticsService(statisticsRepository)

	return &Module{
		diaryHandler:          handler.NewDiaryHandler(diaryService),
		diaryReadHandler:      handler.NewDiaryReadHandler(diaryReadService),
		diaryMutationHandler:  handler.NewDiaryMutationHandler(diaryMutationService),
		diaryDiscoveryHandler: handler.NewDiaryDiscoveryHandler(diaryDiscoveryService),
		entryHandler:          handler.NewEntryHandler(entryService),
		entryReadHandler:      handler.NewEntryReadHandler(entryReadService),
		entryUpdateHandler:    handler.NewEntryUpdateHandler(entryUpdateService),
		entryDeleteHandler:    handler.NewEntryDeleteHandler(entryDeleteService),
		accessHandler:         handler.NewAccessHandler(accessService),
		accessReadHandler:     handler.NewAccessReadHandler(accessReadService),
		accessUpdateHandler:   handler.NewAccessUpdateHandler(accessUpdateService),
		accessRevokeHandler:   handler.NewAccessRevokeHandler(accessRevokeService),
		statisticsHandler:     handler.NewStatisticsHandler(statisticsService),
		entrySearchHandler:    entrySearchHandler,
		authenticate:          authenticate,
	}
}

func (m *Module) RegisterRoutes(router chi.Router) {
	router.With(m.authenticate).Get("/entries/search", m.entrySearchHandler.Search)
	router.With(m.authenticate).Get("/statistics/dashboard", m.statisticsHandler.GetDashboard)
	router.Route("/diaries", func(r chi.Router) {

		r.Use(m.authenticate)

		// Diary management
		r.Post("/", m.diaryHandler.Create)
		r.Get("/", m.diaryDiscoveryHandler.List)
		r.Get("/{id}", m.diaryReadHandler.GetByID)
		r.Get("/{id}/statistics", m.statisticsHandler.GetDiary)
		r.Patch("/{id}", m.diaryMutationHandler.Update)
		r.Delete("/{id}", m.diaryMutationHandler.Delete)

		// Entry management
		r.Post("/{id}/entries", m.entryHandler.Create)
		r.Get("/{id}/entries", m.entryReadHandler.List)
		r.Get("/{id}/entries/{entryId}", m.entryReadHandler.GetByID)
		r.Patch("/{id}/entries/{entryId}", m.entryUpdateHandler.Update)
		r.Delete("/{id}/entries/{entryId}", m.entryDeleteHandler.Delete)

		// Access management
		r.Post("/{id}/access", m.accessHandler.Grant)
		r.Get("/{id}/access", m.accessReadHandler.List)
		r.Patch("/{id}/access/{userId}", m.accessUpdateHandler.UpdatePermission)
		r.Delete("/{id}/access/{userId}", m.accessRevokeHandler.Revoke)
	})
}
