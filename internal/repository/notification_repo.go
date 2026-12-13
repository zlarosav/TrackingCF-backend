package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zlarosav/trackingcf-backend/internal/domain"
)

type NotificationRepository struct {
	pool *pgxpool.Pool
}

func NewNotificationRepository(pool *pgxpool.Pool) *NotificationRepository {
	return &NotificationRepository{pool: pool}
}

func (r *NotificationRepository) ExistsRecent(ctx context.Context, notifType, relatedID string) (bool, error) {
	var exists int
	err := r.pool.QueryRow(ctx, `
		SELECT 1 FROM notifications
		WHERE type = $1 AND related_id = $2
		  AND created_at > CURRENT_TIMESTAMP - INTERVAL '24 hours'
		LIMIT 1
	`, notifType, relatedID).Scan(&exists)
	if err != nil {
		return false, nil
	}
	return exists == 1, nil
}

func (r *NotificationRepository) Create(ctx context.Context, notifType, message string, relatedID, link *string, expiresAt time.Time) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO notifications (type, message, related_id, link, expires_at)
		VALUES ($1, $2, $3, $4, $5)
	`, notifType, message, relatedID, link, expiresAt.UTC())
	return err
}

func (r *NotificationRepository) ListActive(ctx context.Context, limit int) ([]domain.Notification, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, type, message, related_id, link, created_at, expires_at
		FROM notifications
		WHERE (expires_at IS NULL OR expires_at > NOW())
		ORDER BY created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]domain.Notification, 0)
	for rows.Next() {
		var n domain.Notification
		if err := rows.Scan(&n.ID, &n.Type, &n.Message, &n.RelatedID, &n.Link, &n.CreatedAt, &n.ExpiresAt); err != nil {
			return nil, err
		}
		list = append(list, n)
	}
	return list, rows.Err()
}
