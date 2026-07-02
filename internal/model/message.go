package model

import (
	"time"

	"github.com/google/uuid"
)

type Message struct {
	ID             uuid.UUID  `db:"id"              json:"id"`
	ConversationID uuid.UUID  `db:"conversation_id" json:"conversation_id"`
	SenderID       uuid.UUID  `db:"sender_id"        json:"sender_id"`
	Content        string     `db:"content"          json:"content"`
	MediaURL       *string    `db:"media_url"        json:"media_url,omitempty"`
	Type           string     `db:"type"             json:"type"`
	CreatedAt      time.Time  `db:"created_at"       json:"created_at"`
	DeletedAt      *time.Time `db:"deleted_at"       json:"deleted_at,omitempty"`
}
