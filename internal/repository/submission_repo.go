package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zlarosav/trackingcf-backend/internal/domain"
	"github.com/zlarosav/trackingcf-backend/internal/external/codeforces"
)

type SubmissionRepository struct {
	pool *pgxpool.Pool
}

func NewSubmissionRepository(pool *pgxpool.Pool) *SubmissionRepository {
	return &SubmissionRepository{pool: pool}
}

func parseTagsJSON(raw []byte) []string {
	if len(raw) == 0 {
		return []string{}
	}
	var tags []string
	if err := json.Unmarshal(raw, &tags); err != nil || tags == nil {
		return []string{}
	}
	return tags
}

func (r *SubmissionRepository) BulkUpsert(ctx context.Context, userID int, submissions []domain.SubmissionInput) (int, error) {
	if len(submissions) == 0 {
		return 0, nil
	}

	// Process in safe chunks of 500 to stay well below PostgreSQL parameter limits (65535).
	const chunkSize = 500
	totalAffected := 0

	for start := 0; start < len(submissions); start += chunkSize {
		end := start + chunkSize
		if end > len(submissions) {
			end = len(submissions)
		}
		chunk := submissions[start:end]

		var b strings.Builder
		b.WriteString(`INSERT INTO submissions (user_id, platform, contest_id, problem_index, problem_name, rating, tags, submission_time) VALUES `)

		args := make([]any, 0, len(chunk)*8)
		paramIdx := 1
		for i, sub := range chunk {
			if i > 0 {
				b.WriteString(", ")
			}
			platform := sub.Platform
			if platform == "" {
				platform = "CODEFORCES"
			}
			tags := sub.Tags
			if tags == nil {
				tags = []string{}
			}
			tagsJSON, err := json.Marshal(tags)
			if err != nil {
				tagsJSON = []byte("[]")
			}

			fmt.Fprintf(&b, "($%d, $%d, $%d, $%d, $%d, $%d, $%d, $%d)",
				paramIdx, paramIdx+1, paramIdx+2, paramIdx+3, paramIdx+4, paramIdx+5, paramIdx+6, paramIdx+7)
			paramIdx += 8
			args = append(args, userID, platform, sub.ContestID, sub.ProblemIndex, sub.ProblemName, sub.Rating, tagsJSON, sub.SubmissionTime.UTC())
		}

		b.WriteString(`
			ON CONFLICT (user_id, contest_id, problem_index) DO UPDATE SET
				platform = EXCLUDED.platform,
				problem_name = EXCLUDED.problem_name,
				rating = EXCLUDED.rating,
				tags = EXCLUDED.tags,
				submission_time = GREATEST(submissions.submission_time, EXCLUDED.submission_time)`)

		tag, err := r.pool.Exec(ctx, b.String(), args...)
		if err != nil {
			return totalAffected, err
		}
		totalAffected += int(tag.RowsAffected())
	}

	return totalAffected, nil
}

func (r *SubmissionRepository) FindGlobalLatest(ctx context.Context, platforms []string, dateFrom *time.Time, sortBy, order string, limit int) ([]domain.GlobalSubmission, error) {
	query := `
		SELECT
			s.id,
			s.platform,
			s.contest_id,
			s.problem_index,
			s.problem_name,
			s.rating,
			s.tags,
			s.submission_time,
			u.handle,
			u.avatar_url
		FROM submissions s
		JOIN users u ON s.user_id = u.id
		WHERE u.enabled = TRUE AND u.is_hidden = FALSE`

	args := make([]any, 0, len(platforms)+2)
	if len(platforms) == 1 {
		args = append(args, platforms[0])
		query += fmt.Sprintf(" AND s.platform = $%d", len(args))
	} else if len(platforms) > 1 {
		placeholders := make([]string, 0, len(platforms))
		for _, p := range platforms {
			args = append(args, p)
			placeholders = append(placeholders, fmt.Sprintf("$%d", len(args)))
		}
		query += " AND s.platform IN (" + strings.Join(placeholders, ", ") + ")"
	}

	if dateFrom != nil {
		args = append(args, dateFrom.UTC())
		query += fmt.Sprintf(" AND s.submission_time >= $%d", len(args))
	}

	safeSort := "submission_time"
	switch sortBy {
	case "rating", "created_at", "submission_time":
		safeSort = sortBy
	}
	safeOrder := "DESC"
	if strings.EqualFold(order, "asc") {
		safeOrder = "ASC"
	}

	if limit <= 0 {
		limit = 20
	}
	args = append(args, limit)
	query += fmt.Sprintf(" ORDER BY s.%s %s LIMIT $%d", safeSort, safeOrder, len(args))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]domain.GlobalSubmission, 0)
	for rows.Next() {
		var s domain.GlobalSubmission
		var tagsRaw []byte
		if err := rows.Scan(
			&s.ID, &s.Platform, &s.ContestID, &s.ProblemIndex, &s.ProblemName,
			&s.Rating, &tagsRaw, &s.SubmissionTime, &s.Handle, &s.AvatarURL,
		); err != nil {
			return nil, err
		}
		s.Tags = parseTagsJSON(tagsRaw)
		s.AvatarURL = codeforces.NormalizeAvatarURLPtr(s.AvatarURL)
		list = append(list, s)
	}
	return list, rows.Err()
}

func buildUserSubmissionWhere(userID int, filters domain.SubmissionFilter) (string, []any) {
	var b strings.Builder
	b.WriteString(" WHERE user_id = $1")
	args := []any{userID}

	if filters.RatingMin != nil {
		args = append(args, *filters.RatingMin)
		fmt.Fprintf(&b, " AND (rating >= $%d OR rating IS NULL)", len(args))
	}
	if filters.RatingMax != nil {
		args = append(args, *filters.RatingMax)
		fmt.Fprintf(&b, " AND (rating <= $%d OR rating IS NULL)", len(args))
	}
	if filters.DateFrom != "" {
		args = append(args, filters.DateFrom)
		fmt.Fprintf(&b, " AND submission_time >= $%d", len(args))
	}
	if filters.DateTo != "" {
		args = append(args, filters.DateTo)
		fmt.Fprintf(&b, " AND submission_time <= $%d", len(args))
	}
	if filters.NoRating {
		b.WriteString(" AND rating IS NULL")
	}
	return b.String(), args
}

func (r *SubmissionRepository) FindByUser(ctx context.Context, userID int, filters domain.SubmissionFilter) ([]domain.Submission, error) {
	whereClause, args := buildUserSubmissionWhere(userID, filters)
	query := "SELECT id, user_id, platform, contest_id, problem_index, problem_name, rating, tags, submission_time, created_at FROM submissions" + whereClause

	safeOrder := "DESC"
	if strings.EqualFold(filters.Order, "asc") {
		safeOrder = "ASC"
	}
	if filters.SortBy == "rating" {
		query += fmt.Sprintf(" ORDER BY rating %s, submission_time DESC", safeOrder)
	} else {
		query += fmt.Sprintf(" ORDER BY submission_time %s", safeOrder)
	}

	limit := filters.Limit
	if limit <= 0 {
		limit = 100
	}
	offset := filters.Offset
	if offset < 0 {
		offset = 0
	}
	args = append(args, limit, offset)
	query += fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)-1, len(args))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]domain.Submission, 0)
	for rows.Next() {
		var s domain.Submission
		var tagsRaw []byte
		if err := rows.Scan(
			&s.ID, &s.UserID, &s.Platform, &s.ContestID, &s.ProblemIndex,
			&s.ProblemName, &s.Rating, &tagsRaw, &s.SubmissionTime, &s.CreatedAt,
		); err != nil {
			return nil, err
		}
		s.Tags = parseTagsJSON(tagsRaw)
		list = append(list, s)
	}
	return list, rows.Err()
}

func (r *SubmissionRepository) CountByUser(ctx context.Context, userID int, filters domain.SubmissionFilter) (int, error) {
	whereClause, args := buildUserSubmissionWhere(userID, filters)
	var total int
	err := r.pool.QueryRow(ctx, "SELECT COUNT(*) FROM submissions"+whereClause, args...).Scan(&total)
	return total, err
}

func (r *SubmissionRepository) FindLatestByUser(ctx context.Context, userID, limit int) ([]domain.Submission, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, user_id, platform, contest_id, problem_index, problem_name, rating, tags, submission_time, created_at
		FROM submissions
		WHERE user_id = $1
		ORDER BY submission_time DESC
		LIMIT $2
	`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]domain.Submission, 0)
	for rows.Next() {
		var s domain.Submission
		var tagsRaw []byte
		if err := rows.Scan(
			&s.ID, &s.UserID, &s.Platform, &s.ContestID, &s.ProblemIndex,
			&s.ProblemName, &s.Rating, &tagsRaw, &s.SubmissionTime, &s.CreatedAt,
		); err != nil {
			return nil, err
		}
		s.Tags = parseTagsJSON(tagsRaw)
		list = append(list, s)
	}
	return list, rows.Err()
}

// PracticeHistory reads every solved Codeforces problem, without UI pagination.
func (r *SubmissionRepository) PracticeHistory(ctx context.Context, userID int) ([]domain.Submission, error) {
	rows, err := r.pool.Query(ctx, `SELECT contest_id, problem_index, rating, tags, submission_time
		FROM submissions WHERE user_id=$1 AND platform='CODEFORCES'`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var history []domain.Submission
	for rows.Next() {
		var s domain.Submission
		var tags []byte
		if err := rows.Scan(&s.ContestID, &s.ProblemIndex, &s.Rating, &tags, &s.SubmissionTime); err != nil {
			return nil, err
		}
		s.Tags = parseTagsJSON(tags)
		history = append(history, s)
	}
	return history, rows.Err()
}

func (r *SubmissionRepository) GetLastSubmissionTimeByPlatform(ctx context.Context, userID int, platform string) (*time.Time, error) {
	var ts *time.Time
	err := r.pool.QueryRow(ctx, `
		SELECT MAX(submission_time)
		FROM submissions
		WHERE user_id = $1 AND platform = $2
	`, userID, platform).Scan(&ts)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return ts, err
}

func (r *SubmissionRepository) GetSubmissionTimesByUser(ctx context.Context, userID int) ([]time.Time, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT submission_time
		FROM submissions
		WHERE user_id = $1
		ORDER BY submission_time DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	times := make([]time.Time, 0)
	for rows.Next() {
		var t time.Time
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		times = append(times, t)
	}
	return times, rows.Err()
}
