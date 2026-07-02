package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/snaply/message-service/internal/service"
	"go.uber.org/zap"
)

type ConversationHandler struct {
	conversations service.ConversationService
	log           *zap.Logger
}

func NewConversationHandler(conversations service.ConversationService, log *zap.Logger) *ConversationHandler {
	return &ConversationHandler{conversations: conversations, log: log}
}

func (h *ConversationHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(r)
	if !ok {
		respondError(w, http.StatusUnauthorized, "missing user identity")
		return
	}

	page, err := h.conversations.ListForUser(r.Context(), userID, r.URL.Query().Get("cursor"), parseLimit(r, 20))
	if err != nil {
		h.log.Error("list conversations error", zap.Error(err))
		respondError(w, http.StatusInternalServerError, "internal error")
		return
	}

	respondJSON(w, http.StatusOK, map[string]any{
		"data":        page.Conversations,
		"next_cursor": page.NextCursor,
	})
}

func (h *ConversationHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(r)
	if !ok {
		respondError(w, http.StatusUnauthorized, "missing user identity")
		return
	}

	var req struct {
		ParticipantID string `json:"participant_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	participantID, err := uuid.Parse(req.ParticipantID)
	if err != nil {
		respondError(w, http.StatusBadRequest, "invalid participant_id")
		return
	}

	conv, err := h.conversations.GetOrCreate(r.Context(), userID, participantID)
	if err != nil {
		if errors.Is(err, service.ErrCannotMessageSelf) {
			respondError(w, http.StatusBadRequest, "cannot start a conversation with yourself")
			return
		}
		h.log.Error("create conversation error", zap.Error(err))
		respondError(w, http.StatusInternalServerError, "internal error")
		return
	}

	respondJSON(w, http.StatusOK, conv)
}
