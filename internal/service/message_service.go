package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/segmentio/kafka-go"
	"github.com/snaply/message-service/internal/model"
	"github.com/snaply/message-service/internal/repository"
	"github.com/snaply/message-service/internal/wsclient"
	"go.uber.org/zap"
)

const (
	topicMessageSent    = "message.sent"
	topicMessageRead    = "message.read"
	topicMessageDeleted = "message.deleted"
)

type MessagePage struct {
	Messages   []*model.Message
	NextCursor string
}

type SendMessageInput struct {
	ConversationID uuid.UUID
	SenderID       uuid.UUID
	Content        string
	Type           string
}

type MessageService interface {
	Send(ctx context.Context, input SendMessageInput) (*model.Message, error)
	ListForConversation(ctx context.Context, conversationID, callerID uuid.UUID, cursor string, limit int) (*MessagePage, error)
	MarkRead(ctx context.Context, conversationID, userID, lastMessageID uuid.UUID) error
	Delete(ctx context.Context, messageID, senderID uuid.UUID) error
}

type messageService struct {
	messages      repository.MessageRepository
	conversations repository.ConversationRepository
	kafka         *kafka.Writer
	redis         *redis.Client
	ws            *wsclient.Client
	log           *zap.Logger
}

func NewMessageService(
	messages repository.MessageRepository,
	conversations repository.ConversationRepository,
	kafkaWriter *kafka.Writer,
	redisClient *redis.Client,
	ws *wsclient.Client,
	log *zap.Logger,
) MessageService {
	return &messageService{messages: messages, conversations: conversations, kafka: kafkaWriter, redis: redisClient, ws: ws, log: log}
}

func (s *messageService) isOnline(ctx context.Context, userID uuid.UUID) bool {
	n, err := s.redis.Exists(ctx, fmt.Sprintf("online:%s", userID)).Result()
	if err != nil {
		s.log.Warn("redis online check failed", zap.Error(err))
		return false
	}
	return n > 0
}

func (s *messageService) requireParticipant(ctx context.Context, conversationID, userID uuid.UUID) (*model.Conversation, error) {
	conv, err := s.conversations.FindByID(ctx, conversationID.String())
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrConversationNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("fetching conversation: %w", err)
	}
	if conv.ParticipantOneID != userID && conv.ParticipantTwoID != userID {
		return nil, ErrForbidden
	}
	return conv, nil
}

func (s *messageService) Send(ctx context.Context, input SendMessageInput) (*model.Message, error) {
	conv, err := s.requireParticipant(ctx, input.ConversationID, input.SenderID)
	if err != nil {
		return nil, err
	}

	msgType := input.Type
	if msgType == "" {
		msgType = "text"
	}

	msg := &model.Message{
		ID:             uuid.New(),
		ConversationID: input.ConversationID,
		SenderID:       input.SenderID,
		Content:        input.Content,
		Type:           msgType,
		CreatedAt:      time.Now().UTC(),
	}

	if err := s.messages.Insert(ctx, msg); err != nil {
		return nil, fmt.Errorf("inserting message: %w", err)
	}

	if err := s.conversations.UpdateLastMessage(ctx, conv.ID.String(), msg.ID.String(), msg.CreatedAt); err != nil {
		s.log.Warn("failed to update conversation last message", zap.Error(err))
	}

	recipientID := otherParticipant(conv, input.SenderID)

	// Publish + real-time push run async — a slow Kafka broker or disconnected
	// recipient must never delay the HTTP response to the sender.
	go s.publishMessageSent(msg, recipientID)
	go s.deliverNewMessage(msg, recipientID)

	return msg, nil
}

func (s *messageService) publishMessageSent(msg *model.Message, recipientID uuid.UUID) {
	preview := msg.Content
	if len(preview) > 100 {
		preview = preview[:100]
	}
	event := map[string]any{
		"message_id":      msg.ID,
		"conversation_id": msg.ConversationID,
		"sender_id":       msg.SenderID,
		"recipient_id":    recipientID,
		"content_preview": preview,
		"timestamp":       msg.CreatedAt,
	}
	data, _ := json.Marshal(event)
	if err := s.kafka.WriteMessages(context.Background(), kafka.Message{
		Topic: topicMessageSent,
		Key:   []byte(msg.ID.String()),
		Value: data,
	}); err != nil {
		s.log.Warn("failed to publish message.sent event", zap.Error(err), zap.String("message_id", msg.ID.String()))
	}
}

func (s *messageService) deliverNewMessage(msg *model.Message, recipientID uuid.UUID) {
	ctx := context.Background()
	// Redis is checked first purely to skip a pointless HTTP round-trip to api-gateway
	// when the recipient clearly isn't connected — message.sent is published to Kafka
	// regardless, so notification-service still persists a message_received notification
	// for offline recipients even if this check is stale or skipped.
	if !s.isOnline(ctx, recipientID) {
		return
	}

	delivered, err := s.ws.Send(ctx, recipientID, map[string]any{
		"type": "message.new",
		"data": msg,
	})
	if err != nil {
		s.log.Warn("ws delivery failed for message.new", zap.Error(err))
		return
	}
	if !delivered {
		s.log.Debug("recipient not connected for message.new", zap.String("recipient_id", recipientID.String()))
	}
}

func (s *messageService) ListForConversation(ctx context.Context, conversationID, callerID uuid.UUID, cursor string, limit int) (*MessagePage, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	if _, err := s.requireParticipant(ctx, conversationID, callerID); err != nil {
		return nil, err
	}

	messages, nextCursor, err := s.messages.FindByConversation(ctx, conversationID.String(), cursor, limit)
	if err != nil {
		return nil, fmt.Errorf("listing messages: %w", err)
	}
	if messages == nil {
		messages = []*model.Message{}
	}
	return &MessagePage{Messages: messages, NextCursor: nextCursor}, nil
}

func (s *messageService) MarkRead(ctx context.Context, conversationID, userID, lastMessageID uuid.UUID) error {
	conv, err := s.requireParticipant(ctx, conversationID, userID)
	if err != nil {
		return err
	}

	if err := s.messages.MarkRead(ctx, conversationID.String(), userID.String(), lastMessageID.String()); err != nil {
		return fmt.Errorf("marking read: %w", err)
	}

	go s.publishMessageRead(conversationID, userID, lastMessageID)
	go s.deliverRead(conv, userID, conversationID, lastMessageID)

	return nil
}

func (s *messageService) publishMessageRead(conversationID, userID, lastMessageID uuid.UUID) {
	event := map[string]any{
		"conversation_id":      conversationID,
		"user_id":              userID,
		"last_read_message_id": lastMessageID,
		"timestamp":            time.Now().UTC(),
	}
	data, _ := json.Marshal(event)
	if err := s.kafka.WriteMessages(context.Background(), kafka.Message{
		Topic: topicMessageRead,
		Key:   []byte(conversationID.String()),
		Value: data,
	}); err != nil {
		s.log.Warn("failed to publish message.read event", zap.Error(err))
	}
}

func (s *messageService) deliverRead(conv *model.Conversation, userID, conversationID, lastMessageID uuid.UUID) {
	recipientID := otherParticipant(conv, userID)
	delivered, err := s.ws.Send(context.Background(), recipientID, map[string]any{
		"type": "conversation.read",
		"data": map[string]any{
			"conversation_id":      conversationID,
			"user_id":              userID,
			"last_read_message_id": lastMessageID,
		},
	})
	if err != nil {
		s.log.Warn("ws delivery failed for conversation.read", zap.Error(err))
		return
	}
	if !delivered {
		s.log.Debug("recipient not connected for conversation.read", zap.String("recipient_id", recipientID.String()))
	}
}

func (s *messageService) Delete(ctx context.Context, messageID, senderID uuid.UUID) error {
	msg, err := s.messages.FindByID(ctx, messageID.String())
	if errors.Is(err, repository.ErrNotFound) || (msg != nil && msg.DeletedAt != nil) {
		return ErrMessageNotFound
	}
	if err != nil {
		return fmt.Errorf("fetching message: %w", err)
	}
	if msg.SenderID != senderID {
		return ErrForbidden
	}

	if err := s.messages.SoftDelete(ctx, messageID.String(), senderID.String()); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrMessageNotFound
		}
		return fmt.Errorf("deleting message: %w", err)
	}

	go s.publishMessageDeleted(msg)
	go s.deliverDeleted(context.Background(), msg, senderID)

	return nil
}

func (s *messageService) publishMessageDeleted(msg *model.Message) {
	event := map[string]any{
		"message_id":      msg.ID,
		"conversation_id": msg.ConversationID,
		"sender_id":       msg.SenderID,
		"timestamp":       time.Now().UTC(),
	}
	data, _ := json.Marshal(event)
	if err := s.kafka.WriteMessages(context.Background(), kafka.Message{
		Topic: topicMessageDeleted,
		Key:   []byte(msg.ID.String()),
		Value: data,
	}); err != nil {
		s.log.Warn("failed to publish message.deleted event", zap.Error(err))
	}
}

func (s *messageService) deliverDeleted(ctx context.Context, msg *model.Message, senderID uuid.UUID) {
	conv, err := s.conversations.FindByID(ctx, msg.ConversationID.String())
	if err != nil {
		s.log.Warn("failed to fetch conversation for delete delivery", zap.Error(err))
		return
	}
	recipientID := otherParticipant(conv, senderID)
	delivered, err := s.ws.Send(ctx, recipientID, map[string]any{
		"type": "message.deleted",
		"data": map[string]any{
			"message_id":      msg.ID,
			"conversation_id": msg.ConversationID,
		},
	})
	if err != nil {
		s.log.Warn("ws delivery failed for message.deleted", zap.Error(err))
		return
	}
	if !delivered {
		s.log.Debug("recipient not connected for message.deleted", zap.String("recipient_id", recipientID.String()))
	}
}
