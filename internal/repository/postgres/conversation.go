package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/snaply/message-service/internal/model"
	"github.com/snaply/message-service/internal/repository"
)

type conversationRepo struct {
	db *sqlx.DB
}

func NewConversationRepository(db *sqlx.DB) repository.ConversationRepository {
	return &conversationRepo{db: db}
}

const conversationColumns = `id, participant_one_id, participant_two_id, last_message_id, last_message_at, created_at`

// scanConversation handles the nullable last_message_id/last_message_at columns via
// sql.NullString/sql.NullTime intermediates — google/uuid.UUID and time.Time don't
// support scanning a SQL NULL directly into a *uuid.UUID/*time.Time field.
func scanConversation(scanner interface{ Scan(dest ...any) error }) (*model.Conversation, error) {
	var (
		c         model.Conversation
		lastMsgID sql.NullString
		lastMsgAt sql.NullTime
	)
	if err := scanner.Scan(&c.ID, &c.ParticipantOneID, &c.ParticipantTwoID, &lastMsgID, &lastMsgAt, &c.CreatedAt); err != nil {
		return nil, err
	}
	if lastMsgID.Valid {
		id, err := uuid.Parse(lastMsgID.String)
		if err != nil {
			return nil, err
		}
		c.LastMessageID = &id
	}
	if lastMsgAt.Valid {
		t := lastMsgAt.Time
		c.LastMessageAt = &t
	}
	return &c, nil
}

func (r *conversationRepo) findBetween(ctx context.Context, userOneID, userTwoID string) (*model.Conversation, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT `+conversationColumns+` FROM conversations
		WHERE (participant_one_id = $1 AND participant_two_id = $2)
		   OR (participant_one_id = $2 AND participant_two_id = $1)`,
		userOneID, userTwoID,
	)
	c, err := scanConversation(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return c, err
}

func (r *conversationRepo) FindOrCreate(ctx context.Context, userOneID, userTwoID string) (*model.Conversation, error) {
	if existing, err := r.findBetween(ctx, userOneID, userTwoID); err != nil {
		return nil, err
	} else if existing != nil {
		return existing, nil
	}

	row := r.db.QueryRowContext(ctx, `
		INSERT INTO conversations (participant_one_id, participant_two_id)
		VALUES ($1, $2)
		ON CONFLICT (
			(LEAST(participant_one_id::text, participant_two_id::text)),
			(GREATEST(participant_one_id::text, participant_two_id::text))
		) DO NOTHING
		RETURNING `+conversationColumns,
		userOneID, userTwoID,
	)
	c, err := scanConversation(row)
	if err == nil {
		return c, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	// Lost a race with a concurrent insert for the same pair — the row exists now.
	existing, err := r.findBetween(ctx, userOneID, userTwoID)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, errors.New("conversation not found after concurrent insert")
	}
	return existing, nil
}

func (r *conversationRepo) FindByID(ctx context.Context, id string) (*model.Conversation, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+conversationColumns+` FROM conversations WHERE id = $1`, id)
	c, err := scanConversation(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, repository.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return c, nil
}

func (r *conversationRepo) FindByUserID(ctx context.Context, userID string, cursorStr string, limit int) ([]*model.Conversation, string, error) {
	cur, err := decodeCursor(cursorStr)
	if err != nil {
		return nil, "", err
	}

	base := `SELECT ` + conversationColumns + ` FROM conversations
		WHERE (participant_one_id = $1 OR participant_two_id = $1)`

	var rows *sql.Rows
	if cur == nil {
		rows, err = r.db.QueryContext(ctx, base+`
			ORDER BY COALESCE(last_message_at, created_at) DESC, id DESC LIMIT $2`,
			userID, limit+1)
	} else {
		id, parseErr := uuid.Parse(cur.ID)
		if parseErr != nil {
			return nil, "", parseErr
		}
		rows, err = r.db.QueryContext(ctx, base+`
			AND (COALESCE(last_message_at, created_at), id) < ($3, $4)
			ORDER BY COALESCE(last_message_at, created_at) DESC, id DESC LIMIT $2`,
			userID, limit+1, cur.CA, id)
	}
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()

	var conversations []*model.Conversation
	for rows.Next() {
		c, err := scanConversation(rows)
		if err != nil {
			return nil, "", err
		}
		conversations = append(conversations, c)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}

	var nextCursor string
	if len(conversations) > limit {
		last := conversations[limit-1]
		orderKey := last.CreatedAt
		if last.LastMessageAt != nil {
			orderKey = *last.LastMessageAt
		}
		nextCursor, err = encodeCursor(orderKey, last.ID)
		if err != nil {
			return nil, "", err
		}
		conversations = conversations[:limit]
	}

	return conversations, nextCursor, nil
}

func (r *conversationRepo) UpdateLastMessage(ctx context.Context, conversationID string, messageID string, at time.Time) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE conversations SET last_message_id = $2, last_message_at = $3 WHERE id = $1`,
		conversationID, messageID, at,
	)
	return err
}
