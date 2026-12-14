package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zlarosav/trackingcf-backend/internal/domain"
)

type ChatRepository struct {
	pool *pgxpool.Pool
}

func NewChatRepository(pool *pgxpool.Pool) *ChatRepository {
	return &ChatRepository{pool: pool}
}

func (r *ChatRepository) InsertMessage(ctx context.Context, sessionID, handle, role, message string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO chat_messages (session_id, user_handle, role, message)
		VALUES ($1, $2, $3, $4)
	`, sessionID, handle, role, message)
	return err
}

func (r *ChatRepository) GetHistory(ctx context.Context, sessionID string, limit int) ([]domain.ChatMessage, error) {
	var (
		rows pgx.Rows
		err  error
	)
	if limit > 0 {
		rows, err = r.pool.Query(ctx, `
			SELECT role, message, timestamp
			FROM (
				SELECT id, role, message, timestamp
				FROM chat_messages
				WHERE session_id = $1
				ORDER BY timestamp DESC, id DESC
				LIMIT $2
			) recent
			ORDER BY timestamp ASC, id ASC
		`, sessionID, limit)
	} else {
		rows, err = r.pool.Query(ctx, `
			SELECT role, message, timestamp
			FROM chat_messages
			WHERE session_id = $1
			ORDER BY timestamp ASC, id ASC
		`, sessionID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]domain.ChatMessage, 0)
	for rows.Next() {
		var m domain.ChatMessage
		if err := rows.Scan(&m.Role, &m.Message, &m.Timestamp); err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

func (r *ChatRepository) ClearHistory(ctx context.Context, sessionID string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM chat_messages WHERE session_id = $1`, sessionID)
	return err
}
