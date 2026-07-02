package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/snaply/message-service/internal/client"
	"github.com/snaply/message-service/internal/model"
	"github.com/snaply/message-service/internal/repository"
	"go.uber.org/zap"
)

type ConversationSummary struct {
	Conversation       *model.Conversation `json:"conversation"`
	OtherParticipantID uuid.UUID           `json:"other_participant_id"`
	OtherUsername      string              `json:"other_username"`
	LastMessagePreview string              `json:"last_message_preview"`
	UnreadCount        int                 `json:"unread_count"`
}

type ConversationPage struct {
	Conversations []*ConversationSummary
	NextCursor    string
}

type ConversationService interface {
	GetOrCreate(ctx context.Context, callerID, participantID uuid.UUID) (*model.Conversation, error)
	ListForUser(ctx context.Context, userID uuid.UUID, cursor string, limit int) (*ConversationPage, error)
}

type conversationService struct {
	conversations repository.ConversationRepository
	messages      repository.MessageRepository
	users         *client.UserClient
	log           *zap.Logger
}

func NewConversationService(
	conversations repository.ConversationRepository,
	messages repository.MessageRepository,
	users *client.UserClient,
	log *zap.Logger,
) ConversationService {
	return &conversationService{conversations: conversations, messages: messages, users: users, log: log}
}

func (s *conversationService) GetOrCreate(ctx context.Context, callerID, participantID uuid.UUID) (*model.Conversation, error) {
	if callerID == participantID {
		return nil, ErrCannotMessageSelf
	}
	conv, err := s.conversations.FindOrCreate(ctx, callerID.String(), participantID.String())
	if err != nil {
		return nil, fmt.Errorf("finding or creating conversation: %w", err)
	}
	return conv, nil
}

func (s *conversationService) ListForUser(ctx context.Context, userID uuid.UUID, cursorStr string, limit int) (*ConversationPage, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	conversations, nextCursor, err := s.conversations.FindByUserID(ctx, userID.String(), cursorStr, limit)
	if err != nil {
		return nil, fmt.Errorf("listing conversations: %w", err)
	}

	otherIDs := make([]uuid.UUID, 0, len(conversations))
	for _, c := range conversations {
		otherIDs = append(otherIDs, otherParticipant(c, userID))
	}

	usernames, err := s.users.BatchUsernames(ctx, otherIDs)
	if err != nil {
		s.log.Warn("failed to resolve usernames for conversation list", zap.Error(err))
		usernames = map[uuid.UUID]string{}
	}

	summaries := make([]*ConversationSummary, 0, len(conversations))
	for _, c := range conversations {
		other := otherParticipant(c, userID)

		preview := ""
		if c.LastMessageID != nil {
			if msg, err := s.messages.FindByID(ctx, c.LastMessageID.String()); err == nil && msg != nil {
				preview = msg.Content
			}
		}

		unread, err := s.messages.UnreadCount(ctx, c.ID.String(), userID.String())
		if err != nil {
			s.log.Warn("failed to count unread messages", zap.Error(err), zap.String("conversation_id", c.ID.String()))
		}

		summaries = append(summaries, &ConversationSummary{
			Conversation:       c,
			OtherParticipantID: other,
			OtherUsername:      usernames[other],
			LastMessagePreview: preview,
			UnreadCount:        unread,
		})
	}

	return &ConversationPage{Conversations: summaries, NextCursor: nextCursor}, nil
}

func otherParticipant(c *model.Conversation, userID uuid.UUID) uuid.UUID {
	if c.ParticipantOneID == userID {
		return c.ParticipantTwoID
	}
	return c.ParticipantOneID
}
