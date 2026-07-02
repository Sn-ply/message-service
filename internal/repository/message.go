package repository

import (
	"context"

	"github.com/snaply/message-service/internal/model"
)

type MessageRepository interface {
	Insert(ctx context.Context, m *model.Message) error
	FindByConversation(ctx context.Context, conversationID string, cursor string, limit int) ([]*model.Message, string, error)
	FindByID(ctx context.Context, id string) (*model.Message, error)
	SoftDelete(ctx context.Context, id string, senderID string) error
	MarkRead(ctx context.Context, conversationID string, userID string, lastMessageID string) error

	// UnreadCount counts messages in conversationID sent by someone other than userID,
	// after userID's last-read message — needed so the inbox list can show an unread
	// indicator per conversation without the caller re-deriving it from raw message rows.
	UnreadCount(ctx context.Context, conversationID string, userID string) (int, error)
}
