package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/snaply/message-service/internal/service"
	"go.uber.org/zap"
)

type MessageHandler struct {
	messages service.MessageService
	log      *zap.Logger
}

func NewMessageHandler(messages service.MessageService, log *zap.Logger) *MessageHandler {
	return &MessageHandler{messages: messages, log: log}
}

func conversationIDParam(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	return id, err == nil
}

func (h *MessageHandler) ListMessages(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(r)
	if !ok {
		respondError(w, http.StatusUnauthorized, "missing user identity")
		return
	}
	conversationID, ok := conversationIDParam(r)
	if !ok {
		respondError(w, http.StatusBadRequest, "invalid conversation id")
		return
	}

	page, err := h.messages.ListForConversation(r.Context(), conversationID, userID, r.URL.Query().Get("cursor"), parseLimit(r, 20))
	if err != nil {
		h.respondServiceErr(w, err)
		return
	}

	respondJSON(w, http.StatusOK, map[string]any{
		"data":        page.Messages,
		"next_cursor": page.NextCursor,
	})
}

func (h *MessageHandler) SendMessage(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(r)
	if !ok {
		respondError(w, http.StatusUnauthorized, "missing user identity")
		return
	}
	conversationID, ok := conversationIDParam(r)
	if !ok {
		respondError(w, http.StatusBadRequest, "invalid conversation id")
		return
	}

	var req struct {
		Content string `json:"content"`
		Type    string `json:"type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	msg, err := h.messages.Send(r.Context(), service.SendMessageInput{
		ConversationID: conversationID,
		SenderID:       userID,
		Content:        req.Content,
		Type:           req.Type,
	})
	if err != nil {
		h.respondServiceErr(w, err)
		return
	}

	respondJSON(w, http.StatusCreated, msg)
}

func (h *MessageHandler) MarkRead(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(r)
	if !ok {
		respondError(w, http.StatusUnauthorized, "missing user identity")
		return
	}
	conversationID, ok := conversationIDParam(r)
	if !ok {
		respondError(w, http.StatusBadRequest, "invalid conversation id")
		return
	}

	var req struct {
		LastMessageID string `json:"last_message_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	lastMessageID, err := uuid.Parse(req.LastMessageID)
	if err != nil {
		respondError(w, http.StatusBadRequest, "invalid last_message_id")
		return
	}

	if err := h.messages.MarkRead(r.Context(), conversationID, userID, lastMessageID); err != nil {
		h.respondServiceErr(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *MessageHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(r)
	if !ok {
		respondError(w, http.StatusUnauthorized, "missing user identity")
		return
	}
	messageID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		respondError(w, http.StatusBadRequest, "invalid message id")
		return
	}

	if err := h.messages.Delete(r.Context(), messageID, userID); err != nil {
		h.respondServiceErr(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *MessageHandler) respondServiceErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrConversationNotFound), errors.Is(err, service.ErrMessageNotFound):
		respondError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, service.ErrForbidden):
		respondError(w, http.StatusForbidden, err.Error())
	default:
		h.log.Error("message handler error", zap.Error(err))
		respondError(w, http.StatusInternalServerError, "internal error")
	}
}
