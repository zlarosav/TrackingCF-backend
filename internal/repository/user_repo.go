package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zlarosav/trackingcf-backend/internal/domain"
	"github.com/zlarosav/trackingcf-backend/internal/external/codeforces"
)

type UserRepository struct {
	pool *pgxpool.Pool
}

func NewUserRepository(pool *pgxpool.Pool) *UserRepository {
	return &UserRepository{pool: pool}
}

func (r *UserRepository) FindAllOrdered(ctx context.Context) ([]domain.User, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT u.id, u.handle, u.leetcode_handle, u.atcoder_handle, u.codechef_handle,
		       u.avatar_url, u.rating, u.rank, u.last_submission_time,
		       u.current_streak, u.last_streak_date, u.rating_history,
		       u.enabled, u.is_hidden, u.created_at, u.last_updated
		FROM users u
		LEFT JOIN user_stats s ON u.id = s.user_id
		ORDER BY COALESCE(s.total_score, 0) DESC, u.handle ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := make([]domain.User, 0)
	for rows.Next() {
		var u domain.User
		var ratingHistory []byte
		if err := rows.Scan(
			&u.ID, &u.Handle, &u.LeetCodeHandle, &u.AtCoderHandle, &u.CodeChefHandle,
			&u.AvatarURL, &u.Rating, &u.Rank, &u.LastSubmissionTime,
			&u.CurrentStreak, &u.LastStreakDate, &ratingHistory,
			&u.Enabled, &u.IsHidden, &u.CreatedAt, &u.LastUpdated,
		); err != nil {
			return nil, err
		}
		u.AvatarURL = codeforces.NormalizeAvatarURLPtr(u.AvatarURL)
		if len(ratingHistory) > 0 {
			u.RatingHistory = json.RawMessage(ratingHistory)
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

func (r *UserRepository) FindLeaderboard(ctx context.Context, dateFrom *time.Time) ([]domain.LeaderboardUser, error) {
	query := `
		SELECT
			u.id,
			u.handle,
			u.avatar_url,
			u.rating,
			u.rank,
			u.last_updated,
			u.current_streak,
			u.last_streak_date,
			COUNT(DISTINCT s.id) AS total_submissions,
			COALESCE(SUM(CASE WHEN s.rating IS NULL OR s.rating = 0 THEN 1 ELSE 0 END), 0) AS count_no_rating,
			COALESCE(SUM(CASE WHEN s.rating >= 800 AND s.rating <= 900 THEN 1 ELSE 0 END), 0) AS count_800_900,
			COALESCE(SUM(CASE WHEN s.rating = 1000 THEN 1 ELSE 0 END), 0) AS count_1000,
			COALESCE(SUM(CASE WHEN s.rating = 1100 THEN 1 ELSE 0 END), 0) AS count_1100,
			COALESCE(SUM(CASE WHEN s.rating >= 1200 THEN 1 ELSE 0 END), 0) AS count_1200_plus,
			(
				COALESCE(SUM(CASE WHEN s.rating IS NULL OR s.rating = 0 THEN 1 ELSE 0 END), 0) +
				COALESCE(SUM(CASE WHEN s.rating >= 800 AND s.rating <= 900 THEN 1 ELSE 0 END), 0) +
				COALESCE(SUM(CASE WHEN s.rating = 1000 THEN 1 ELSE 0 END), 0) * 2 +
				COALESCE(SUM(CASE WHEN s.rating = 1100 THEN 1 ELSE 0 END), 0) * 3 +
				COALESCE(SUM(CASE WHEN s.rating >= 1200 THEN 1 ELSE 0 END), 0) * 5
			) AS total_score
		FROM users u
		LEFT JOIN submissions s ON u.id = s.user_id
		WHERE u.enabled = TRUE AND u.is_hidden = FALSE`

	args := make([]any, 0, 1)
	if dateFrom != nil {
		args = append(args, dateFrom.UTC())
		query += fmt.Sprintf(" AND s.submission_time >= $%d", len(args))
	}
	query += `
		GROUP BY u.id, u.handle, u.avatar_url, u.rating, u.rank, u.last_updated, u.current_streak, u.last_streak_date
		ORDER BY total_score DESC, u.handle ASC`

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]domain.LeaderboardUser, 0)
	for rows.Next() {
		var u domain.LeaderboardUser
		if err := rows.Scan(
			&u.ID, &u.Handle, &u.AvatarURL, &u.Rating, &u.Rank, &u.LastUpdated,
			&u.CurrentStreak, &u.LastStreakDate,
			&u.TotalSubmissions, &u.CountNoRating, &u.Count800_900, &u.Count1000, &u.Count1100, &u.Count1200Plus, &u.TotalScore,
		); err != nil {
			return nil, err
		}
		u.AvatarURL = codeforces.NormalizeAvatarURLPtr(u.AvatarURL)
		list = append(list, u)
	}
	return list, rows.Err()
}

func (r *UserRepository) FindByHandle(ctx context.Context, handle string) (*domain.User, error) {
	var u domain.User
	var ratingHistory []byte
	err := r.pool.QueryRow(ctx, `
		SELECT id, handle, leetcode_handle, atcoder_handle, codechef_handle,
		       avatar_url, rating, rank, last_submission_time,
		       current_streak, last_streak_date, rating_history,
		       enabled, is_hidden, created_at, last_updated
		FROM users
		WHERE LOWER(handle) = LOWER($1)
	`, handle).Scan(
		&u.ID, &u.Handle, &u.LeetCodeHandle, &u.AtCoderHandle, &u.CodeChefHandle,
		&u.AvatarURL, &u.Rating, &u.Rank, &u.LastSubmissionTime,
		&u.CurrentStreak, &u.LastStreakDate, &ratingHistory,
		&u.Enabled, &u.IsHidden, &u.CreatedAt, &u.LastUpdated,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	u.AvatarURL = codeforces.NormalizeAvatarURLPtr(u.AvatarURL)
	if len(ratingHistory) > 0 {
		u.RatingHistory = json.RawMessage(ratingHistory)
	}
	return &u, nil
}

func (r *UserRepository) FindVisibleCardByHandle(ctx context.Context, handle string) (*domain.User, error) {
	var u domain.User
	err := r.pool.QueryRow(ctx, `
		SELECT id, handle, avatar_url, rating, rank, current_streak, last_streak_date
		FROM users
		WHERE handle = $1 AND enabled = TRUE AND is_hidden = FALSE
	`, handle).Scan(
		&u.ID, &u.Handle, &u.AvatarURL, &u.Rating, &u.Rank, &u.CurrentStreak, &u.LastStreakDate,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	u.AvatarURL = codeforces.NormalizeAvatarURLPtr(u.AvatarURL)
	return &u, nil
}

func (r *UserRepository) FindRatingHistory(ctx context.Context, handle string) (json.RawMessage, bool, error) {
	var raw []byte
	err := r.pool.QueryRow(ctx, `SELECT rating_history FROM users WHERE handle = $1`, handle).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if len(raw) == 0 {
		return json.RawMessage("[]"), true, nil
	}
	return json.RawMessage(raw), true, nil
}

func (r *UserRepository) Create(ctx context.Context, handle string, handles domain.PlatformHandles) (int, error) {
	var id int
	err := r.pool.QueryRow(ctx, `
		INSERT INTO users (handle, leetcode_handle, atcoder_handle, codechef_handle)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, handle, handles.LeetCodeHandle, handles.AtCoderHandle, handles.CodeChefHandle).Scan(&id)
	return id, err
}

func (r *UserRepository) EnsureEmptyStats(ctx context.Context, userID int) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO user_stats (user_id) VALUES ($1)
		ON CONFLICT (user_id) DO NOTHING
	`, userID)
	return err
}

func (r *UserRepository) UpdateUserInfo(ctx context.Context, id int, info domain.UserProfileUpdate) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE users
		SET avatar_url = $1, rating = $2, rank = $3, last_submission_time = $4
		WHERE id = $5
	`, info.AvatarURL, info.Rating, info.Rank, info.LastSubmissionTime, id)
	return err
}

func (r *UserRepository) UpdateLastSubmissionTime(ctx context.Context, id int, ts time.Time) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE users
		SET last_submission_time = $1, last_updated = CURRENT_TIMESTAMP
		WHERE id = $2
	`, ts.UTC(), id)
	return err
}

func (r *UserRepository) UpdatePlatformHandles(ctx context.Context, id int, handles domain.PlatformHandles) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE users
		SET leetcode_handle = $1, atcoder_handle = $2, codechef_handle = $3
		WHERE id = $4
	`, handles.LeetCodeHandle, handles.AtCoderHandle, handles.CodeChefHandle, id)
	return err
}

func (r *UserRepository) UpdateRatingHistory(ctx context.Context, id int, history any) error {
	data, err := json.Marshal(history)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `UPDATE users SET rating_history = $1 WHERE id = $2`, data, id)
	return err
}

func (r *UserRepository) UpdateStreak(ctx context.Context, id int, streak int, lastDate *string) error {
	_, err := r.pool.Exec(ctx, `UPDATE users SET current_streak = $1, last_streak_date = $2 WHERE id = $3`, streak, lastDate, id)
	return err
}

func (r *UserRepository) UpdateLastUpdated(ctx context.Context, id int) error {
	_, err := r.pool.Exec(ctx, `UPDATE users SET last_updated = CURRENT_TIMESTAMP WHERE id = $1`, id)
	return err
}

func (r *UserRepository) UpdateAvatar(ctx context.Context, id int, avatarURL string) error {
	_, err := r.pool.Exec(ctx, `UPDATE users SET avatar_url = $1 WHERE id = $2`, avatarURL, id)
	return err
}

func (r *UserRepository) Rename(ctx context.Context, oldHandle, newHandle string) (bool, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE users SET handle = $1 WHERE handle = $2`, newHandle, oldHandle)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (r *UserRepository) Delete(ctx context.Context, handle string) (bool, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM users WHERE handle = $1`, handle)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (r *UserRepository) ToggleVisibility(ctx context.Context, handle string) (bool, bool, error) {
	var current bool
	err := r.pool.QueryRow(ctx, `SELECT is_hidden FROM users WHERE handle = $1`, handle).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	next := !current
	if _, err := r.pool.Exec(ctx, `UPDATE users SET is_hidden = $1 WHERE handle = $2`, next, handle); err != nil {
		return false, false, err
	}
	return next, true, nil
}

func (r *UserRepository) SetEnabled(ctx context.Context, handle string, explicit *bool) (previous bool, next bool, found bool, err error) {
	err = r.pool.QueryRow(ctx, `SELECT enabled FROM users WHERE handle = $1`, handle).Scan(&previous)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, false, nil
	}
	if err != nil {
		return false, false, false, err
	}
	if explicit != nil {
		next = *explicit
	} else {
		next = !previous
	}
	if _, err := r.pool.Exec(ctx, `UPDATE users SET enabled = $1 WHERE handle = $2`, next, handle); err != nil {
		return false, false, false, err
	}
	return previous, next, true, nil
}

func (r *UserRepository) ListAdminUsers(ctx context.Context) ([]domain.AdminUserItem, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, handle, leetcode_handle, atcoder_handle, codechef_handle, is_hidden, enabled, last_updated
		FROM users
		ORDER BY handle ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]domain.AdminUserItem, 0)
	for rows.Next() {
		var u domain.AdminUserItem
		if err := rows.Scan(&u.ID, &u.Handle, &u.LeetCodeHandle, &u.AtCoderHandle, &u.CodeChefHandle, &u.IsHidden, &u.Enabled, &u.LastUpdated); err != nil {
			return nil, err
		}
		list = append(list, u)
	}
	return list, rows.Err()
}

func (r *UserRepository) GetStatusSummary(ctx context.Context) (domain.UserStatusSummary, error) {
	var s domain.UserStatusSummary
	err := r.pool.QueryRow(ctx, `
		SELECT
			COUNT(*) AS total,
			COUNT(*) FILTER (WHERE enabled) AS enabled,
			COUNT(*) FILTER (WHERE NOT enabled) AS disabled,
			COUNT(*) FILTER (WHERE is_hidden) AS hidden,
			COUNT(*) FILTER (WHERE NOT is_hidden) AS visible
		FROM users
	`).Scan(&s.Total, &s.Enabled, &s.Disabled, &s.Hidden, &s.Visible)
	return s, err
}

func (r *UserRepository) ListDisabledUsers(ctx context.Context) ([]domain.DisabledUserItem, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, handle, is_hidden, enabled, last_updated
		FROM users
		WHERE enabled = FALSE
		ORDER BY last_updated DESC, handle ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]domain.DisabledUserItem, 0)
	for rows.Next() {
		var u domain.DisabledUserItem
		if err := rows.Scan(&u.ID, &u.Handle, &u.IsHidden, &u.Enabled, &u.LastUpdated); err != nil {
			return nil, err
		}
		list = append(list, u)
	}
	return list, rows.Err()
}

func (r *UserRepository) EnableAllDisabled(ctx context.Context) (int, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE users SET enabled = TRUE WHERE enabled = FALSE`)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

func (r *UserRepository) ListEnabledUsers(ctx context.Context) ([]domain.User, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, handle, avatar_url, rating, rank, last_submission_time, current_streak, last_streak_date, enabled, is_hidden
		FROM users
		WHERE enabled = TRUE
		ORDER BY handle ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]domain.User, 0)
	for rows.Next() {
		var u domain.User
		if err := rows.Scan(&u.ID, &u.Handle, &u.AvatarURL, &u.Rating, &u.Rank, &u.LastSubmissionTime, &u.CurrentStreak, &u.LastStreakDate, &u.Enabled, &u.IsHidden); err != nil {
			return nil, err
		}
		u.AvatarURL = codeforces.NormalizeAvatarURLPtr(u.AvatarURL)
		list = append(list, u)
	}
	return list, rows.Err()
}

func (r *UserRepository) ListUsersWithActiveStreak(ctx context.Context) ([]domain.User, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, handle, current_streak, last_streak_date FROM users WHERE current_streak > 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]domain.User, 0)
	for rows.Next() {
		var u domain.User
		if err := rows.Scan(&u.ID, &u.Handle, &u.CurrentStreak, &u.LastStreakDate); err != nil {
			return nil, err
		}
		list = append(list, u)
	}
	return list, rows.Err()
}

func (r *UserRepository) ListUsersWithAvatars(ctx context.Context) ([]domain.User, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, handle, avatar_url FROM users WHERE avatar_url IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]domain.User, 0)
	for rows.Next() {
		var u domain.User
		if err := rows.Scan(&u.ID, &u.Handle, &u.AvatarURL); err != nil {
			return nil, err
		}
		list = append(list, u)
	}
	return list, rows.Err()
}
