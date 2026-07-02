package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/snaply/message-service/internal/service"
	"go.uber.org/zap"
)

func NewRouter(conversations service.ConversationService, messages service.MessageService, log *zap.Logger) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(middleware.RequestID)

	convH := NewConversationHandler(conversations, log)
	msgH := NewMessageHandler(messages, log)

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		respondJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Route("/api/v1/conversations", func(r chi.Router) {
		r.Get("/", convH.List)
		r.Post("/", convH.Create)

		r.Route("/{id}", func(r chi.Router) {
			r.Get("/messages", msgH.ListMessages)
			r.Post("/messages", msgH.SendMessage)
			r.Put("/read", msgH.MarkRead)
		})
	})

	r.Delete("/api/v1/messages/{id}", msgH.Delete)

	return r
}
