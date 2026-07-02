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

type messageRepo struct {
	db *sqlx.DB
}

func NewMessageRepository(db *sqlx.DB) repository.MessageRepository {
	return &messageRepo{db: db}
}

const messageColumns = `id, conversation_id, sender_id, content, media_url, type, created_at, deleted_at`

// scanMessage handles the nullable media_url/deleted_at columns via sql.NullString/
// sql.NullTime intermediates, same reasoning as scanConversation.
func scanMessage(scanner interface{ Scan(dest ...any) error }) (*model.Message, error) {
	var (
		m         model.Message
		mediaURL  sql.NullString
		deletedAt sql.NullTime
	)
	if err := scanner.Scan(&m.ID, &m.ConversationID, &m.SenderID, &m.Content, &mediaURL, &m.Type, &m.CreatedAt, &deletedAt); err != nil {
		return nil, err
	}
	if mediaURL.Valid {
		v := mediaURL.String
		m.MediaURL = &v
	}
	if deletedAt.Valid {
		t := deletedAt.Time
		m.DeletedAt = &t
	}
	return &m, nil
}

func (r *messageRepo) Insert(ctx context.Context, m *model.Message) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO messages (id, conversation_id, sender_id, content, media_url, type, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		m.ID, m.ConversationID, m.SenderID, m.Content, m.MediaURL, m.Type, m.CreatedAt,
	)
	return err
}

func (r *messageRepo) FindByConversation(ctx context.Context, conversationID string, cursorStr string, limit int) ([]*model.Message, string, error) {
	cur, err := decodeCursor(cursorStr)
	if err != nil {
		return nil, "", err
	}

	base := `SELECT ` + messageColumns + ` FROM messages
		WHERE conversation_id = $1 AND deleted_at IS NULL`

	var rows *sql.Rows
	if cur == nil {
		rows, err = r.db.QueryContext(ctx, base+`
			ORDER BY created_at DESC, id DESC LIMIT $2`,
			conversationID, limit+1)
	} else {
		id, parseErr := uuid.Parse(cur.ID)
		if parseErr != nil {
			return nil, "", parseErr
		}
		rows, err = r.db.QueryContext(ctx, base+`
			AND (created_at, id) < ($3, $4)
			ORDER BY created_at DESC, id DESC LIMIT $2`,
			conversationID, limit+1, cur.CA, id)
	}
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()

	var messages []*model.Message
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, "", err
		}
		messages = append(messages, m)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}

	var nextCursor string
	if len(messages) > limit {
		last := messages[limit-1]
		nextCursor, err = encodeCursor(last.CreatedAt, last.ID)
		if err != nil {
			return nil, "", err
		}
		messages = messages[:limit]
	}

	return messages, nextCursor, nil
}

func (r *messageRepo) FindByID(ctx context.Context, id string) (*model.Message, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+messageColumns+` FROM messages WHERE id = $1`, id)
	m, err := scanMessage(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, repository.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return m, nil
}

func (r *messageRepo) SoftDelete(ctx context.Context, id string, senderID string) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE messages SET deleted_at = NOW() WHERE id = $1 AND sender_id = $2 AND deleted_at IS NULL`,
		id, senderID,
	)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return repository.ErrNotFound
	}
	return nil
}

func (r *messageRepo) MarkRead(ctx context.Context, conversationID string, userID string, lastMessageID string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO message_reads (conversation_id, user_id, last_read_message_id, read_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (conversation_id, user_id)
		DO UPDATE SET last_read_message_id = EXCLUDED.last_read_message_id, read_at = EXCLUDED.read_at`,
		conversationID, userID, lastMessageID, time.Now().UTC(),
	)
	return err
}

func (r *messageRepo) UnreadCount(ctx context.Context, conversationID string, userID string) (int, error) {
	var count int
	err := r.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM messages
		WHERE conversation_id = $1
		  AND sender_id != $2
		  AND deleted_at IS NULL
		  AND created_at > COALESCE(
		      (SELECT m.created_at FROM message_reads mr
		       JOIN messages m ON m.id = mr.last_read_message_id
		       WHERE mr.conversation_id = $1 AND mr.user_id = $2),
		      '-infinity'::timestamptz)`,
		conversationID, userID,
	).Scan(&count)
	return count, err
}
