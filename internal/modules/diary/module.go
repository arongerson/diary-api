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
	diaryHandler *handler.DiaryHandler
	authenticate func(http.Handler) http.Handler
}

func NewModule(
	db *sql.DB,
	authenticate func(http.Handler) http.Handler,
) *Module {
	diaryRepository := repository.NewDiaryRepository(db)

	diaryService := service.NewDiaryService(
		diaryRepository,
	)

	diaryHandler := handler.NewDiaryHandler(
		diaryService,
	)

	return &Module{
		diaryHandler: diaryHandler,
		authenticate: authenticate,
	}
}

func (m *Module) RegisterRoutes(
	router chi.Router,
) {
	router.Route("/diaries", func(r chi.Router) {
		r.Use(m.authenticate)

		r.Post("/", m.diaryHandler.Create)
	})
}
