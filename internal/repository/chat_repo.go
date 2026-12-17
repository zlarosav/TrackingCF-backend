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

func (r *ChatRepository) LegacySessionOwner(ctx context.Context, sessionID string, accountID int) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `SELECT COALESCE((
		SELECT details->>'accountId' = ($2::int)::text FROM audit_logs
		WHERE action='CHAT_QUERY' AND details->>'sessionId'=$1 ORDER BY id LIMIT 1
	), FALSE)`, sessionID, accountID).Scan(&ok)
	return ok, err
}

func (r *ChatRepository) GetHistory(ctx context.Context, sessionID string, handle *string, limit int) ([]domain.ChatMessage, error) {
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
				  AND ($3::text IS NULL OR LOWER(user_handle)=LOWER($3))
				ORDER BY timestamp DESC, id DESC
				LIMIT $2
			) recent
			ORDER BY timestamp ASC, id ASC
		`, sessionID, limit, handle)
	} else {
		rows, err = r.pool.Query(ctx, `
			SELECT role, message, timestamp
			FROM chat_messages
			WHERE session_id = $1
			  AND ($2::text IS NULL OR LOWER(user_handle)=LOWER($2))
			ORDER BY timestamp ASC, id ASC
		`, sessionID, handle)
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

func (r *ChatRepository) ClearHistory(ctx context.Context, sessionID string, handle *string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM chat_messages WHERE session_id = $1 AND ($2::text IS NULL OR LOWER(user_handle)=LOWER($2))`, sessionID, handle)
	return err
}
