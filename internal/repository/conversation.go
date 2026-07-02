package repository

import (
	"context"
	"errors"
	"time"

	"github.com/snaply/message-service/internal/model"
)

var ErrNotFound = errors.New("not found")

type ConversationRepository interface {
	FindOrCreate(ctx context.Context, userOneID, userTwoID string) (*model.Conversation, error)
	FindByID(ctx context.Context, id string) (*model.Conversation, error)
	FindByUserID(ctx context.Context, userID string, cursor string, limit int) ([]*model.Conversation, string, error)
	UpdateLastMessage(ctx context.Context, conversationID string, messageID string, at time.Time) error
}
