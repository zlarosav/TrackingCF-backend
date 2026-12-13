package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zlarosav/trackingcf-backend/internal/domain"
)

type AuditRepository struct {
	pool *pgxpool.Pool
}

func NewAuditRepository(pool *pgxpool.Pool) *AuditRepository {
	return &AuditRepository{pool: pool}
}

func (r *AuditRepository) Insert(ctx context.Context, entry domain.AuditEntry) error {
	var detailsJSON []byte
	if entry.Details != nil {
		b, err := json.Marshal(entry.Details)
		if err == nil {
			detailsJSON = b
		}
	}
	_, err := r.pool.Exec(ctx, `
		INSERT INTO audit_logs (admin_id, action, details, ip_address, user_agent)
		VALUES ($1, $2, $3, $4, $5)
	`, entry.AdminID, entry.Action, detailsJSON, entry.IP, entry.UserAgent)
	return err
}

func (r *AuditRepository) GetSummaryByIP(ctx context.Context, actionFilter string) ([]domain.AuditSummaryItem, error) {
	query := `
		SELECT
			l.ip_address,
			MAX(l.timestamp) AS last_active,
			COUNT(*) AS total_requests,
			STRING_AGG(DISTINCT a.username, ', ') AS admin_usernames
		FROM audit_logs l
		LEFT JOIN admins a ON l.admin_id = a.id
		WHERE 1=1`

	args := make([]any, 0, 1)
	if actionFilter != "" {
		args = append(args, actionFilter)
		query += fmt.Sprintf(" AND l.action = $%d", len(args))
	}
	query += `
		GROUP BY l.ip_address
		ORDER BY last_active DESC`

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]domain.AuditSummaryItem, 0)
	for rows.Next() {
		var item domain.AuditSummaryItem
		var usernames *string
		if err := rows.Scan(&item.IP, &item.LastActive, &item.TotalRequests, &usernames); err != nil {
			return nil, err
		}
		if usernames != nil && *usernames != "" {
			parts := strings.Split(*usernames, ", ")
			item.Admins = parts
		} else {
			item.Admins = []string{}
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (r *AuditRepository) FindLogs(ctx context.Context, filter domain.AuditLogFilter) ([]domain.AuditLog, int, error) {
	var where strings.Builder
	where.WriteString(" WHERE 1=1")
	args := make([]any, 0, 4)

	if filter.IP != "" {
		args = append(args, filter.IP)
		fmt.Fprintf(&where, " AND l.ip_address = $%d", len(args))
	}
	if filter.Action != "" {
		args = append(args, filter.Action)
		fmt.Fprintf(&where, " AND l.action = $%d", len(args))
	}
	if filter.StartDate != "" {
		args = append(args, filter.StartDate)
		fmt.Fprintf(&where, " AND l.timestamp >= $%d", len(args))
	}
	if filter.EndDate != "" {
		args = append(args, filter.EndDate+" 23:59:59")
		fmt.Fprintf(&where, " AND l.timestamp <= $%d", len(args))
	}

	var total int
	if err := r.pool.QueryRow(ctx, "SELECT COUNT(*) FROM audit_logs l"+where.String(), args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	page := filter.Page
	if page <= 0 {
		page = 1
	}
	offset := (page - 1) * limit

	queryArgs := append(args, limit, offset)
	query := `
		SELECT l.id, l.admin_id, l.action, l.details, l.ip_address, l.user_agent, l.timestamp, a.username
		FROM audit_logs l
		LEFT JOIN admins a ON l.admin_id = a.id` +
		where.String() +
		fmt.Sprintf(" ORDER BY l.timestamp DESC LIMIT $%d OFFSET $%d", len(queryArgs)-1, len(queryArgs))

	rows, err := r.pool.Query(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	list := make([]domain.AuditLog, 0)
	for rows.Next() {
		var logItem domain.AuditLog
		var details []byte
		if err := rows.Scan(
			&logItem.ID, &logItem.AdminID, &logItem.Action, &details,
			&logItem.IPAddress, &logItem.UserAgent, &logItem.Timestamp, &logItem.Username,
		); err != nil {
			return nil, 0, err
		}
		logItem.IP = logItem.IPAddress
		if len(details) > 0 {
			logItem.Details = json.RawMessage(details)
		} else {
			logItem.Details = json.RawMessage("{}")
		}
		list = append(list, logItem)
	}
	return list, total, rows.Err()
}
