package model

import (
	"time"

	"github.com/google/uuid"
)

type Conversation struct {
	ID               uuid.UUID  `db:"id"                  json:"id"`
	ParticipantOneID uuid.UUID  `db:"participant_one_id"  json:"participant_one_id"`
	ParticipantTwoID uuid.UUID  `db:"participant_two_id"  json:"participant_two_id"`
	LastMessageID    *uuid.UUID `db:"last_message_id"     json:"last_message_id,omitempty"`
	LastMessageAt    *time.Time `db:"last_message_at"     json:"last_message_at,omitempty"`
	CreatedAt        time.Time  `db:"created_at"          json:"created_at"`
}
