package repository

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zlarosav/trackingcf-backend/internal/domain"
)

type StatsRepository struct {
	pool *pgxpool.Pool
}

func NewStatsRepository(pool *pgxpool.Pool) *StatsRepository {
	return &StatsRepository{pool: pool}
}

func (r *StatsRepository) ListRatingsByUser(ctx context.Context, userID int) ([]*int, error) {
	rows, err := r.pool.Query(ctx, `SELECT rating FROM submissions WHERE user_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ratings := make([]*int, 0)
	for rows.Next() {
		var rating *int
		if err := rows.Scan(&rating); err != nil {
			return nil, err
		}
		ratings = append(ratings, rating)
	}
	return ratings, rows.Err()
}

func (r *StatsRepository) UpsertUserStats(ctx context.Context, userID int, stats domain.UserStats) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO user_stats
			(user_id, total_score, count_no_rating, count_800_900, count_1000, count_1100, count_1200_plus)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (user_id) DO UPDATE SET
			total_score = EXCLUDED.total_score,
			count_no_rating = EXCLUDED.count_no_rating,
			count_800_900 = EXCLUDED.count_800_900,
			count_1000 = EXCLUDED.count_1000,
			count_1100 = EXCLUDED.count_1100,
			count_1200_plus = EXCLUDED.count_1200_plus
	`, userID, stats.TotalScore, stats.CountNoRating, stats.Count800_900, stats.Count1000, stats.Count1100, stats.Count1200Plus)
	return err
}

func (r *StatsRepository) GetUserDetailedStats(ctx context.Context, userID int, tz string) (*domain.DetailedStats, error) {
	// 1. Rating distribution
	distRows, err := r.pool.Query(ctx, `
		SELECT category, count
		FROM (
			SELECT
				CASE
					WHEN rating IS NULL THEN 'Sin rating'
					WHEN rating >= 800 AND rating <= 900 THEN '800-900'
					WHEN rating = 1000 THEN '1000'
					WHEN rating = 1100 THEN '1100'
					WHEN rating >= 1200 THEN '1200+'
					ELSE 'Otro'
				END AS category,
				COUNT(*) AS count
			FROM submissions
			WHERE user_id = $1
			GROUP BY 1
		) AS rating_distribution
		ORDER BY array_position(
			ARRAY['Sin rating', '800-900', '1000', '1100', '1200+', 'Otro']::text[],
			category
		)
	`, userID)
	if err != nil {
		return nil, err
	}
	defer distRows.Close()

	ratingDist := make([]domain.RatingDistItem, 0)
	for distRows.Next() {
		var item domain.RatingDistItem
		if err := distRows.Scan(&item.Category, &item.Count); err != nil {
			return nil, err
		}
		ratingDist = append(ratingDist, item)
	}
	if err := distRows.Err(); err != nil {
		return nil, err
	}

	// 2. Temporal progress
	tempRows, err := r.pool.Query(ctx, `
		SELECT
			TO_CHAR(submission_time AT TIME ZONE $1, 'YYYY-MM-DD') AS month,
			SUM(
				CASE
					WHEN rating IS NULL OR rating = 0 THEN 1
					WHEN rating >= 800 AND rating <= 900 THEN 1
					WHEN rating = 1000 THEN 2
					WHEN rating = 1100 THEN 3
					WHEN rating >= 1200 THEN 5
					ELSE 0
				END
			) AS count
		FROM submissions
		WHERE user_id = $2
		GROUP BY 1
		ORDER BY month ASC
	`, tz, userID)
	if err != nil {
		return nil, err
	}
	defer tempRows.Close()

	temporalProgress := make([]domain.TemporalProgressItem, 0)
	for tempRows.Next() {
		var item domain.TemporalProgressItem
		if err := tempRows.Scan(&item.Month, &item.Count); err != nil {
			return nil, err
		}
		temporalProgress = append(temporalProgress, item)
	}
	if err := tempRows.Err(); err != nil {
		return nil, err
	}

	// 3. All tags, ordered by frequency
	tagRows, err := r.pool.Query(ctx, `SELECT tags FROM submissions WHERE user_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	defer tagRows.Close()

	tagCounts := make(map[string]int)
	totalSubmissions := 0
	for tagRows.Next() {
		totalSubmissions++
		var raw []byte
		if err := tagRows.Scan(&raw); err != nil {
			return nil, err
		}
		if len(raw) == 0 {
			continue
		}
		var tags []string
		if err := json.Unmarshal(raw, &tags); err != nil {
			continue
		}
		for _, t := range tags {
			tagCounts[t]++
		}
	}
	if err := tagRows.Err(); err != nil {
		return nil, err
	}

	// 4. General stats
	var general *domain.UserStats
	var gs domain.UserStats
	err = r.pool.QueryRow(ctx, `
		SELECT total_score, count_no_rating, count_800_900, count_1000, count_1100, count_1200_plus
		FROM user_stats
		WHERE user_id = $1
	`, userID).Scan(
		&gs.TotalScore, &gs.CountNoRating, &gs.Count800_900,
		&gs.Count1000, &gs.Count1100, &gs.Count1200Plus,
	)
	if err == nil {
		gs.TotalSubmissions = totalSubmissions
		general = &gs
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	return &domain.DetailedStats{
		GeneralStats:       general,
		RatingDistribution: ratingDist,
		TemporalProgress:   temporalProgress,
		TopTags:            sortedTags(tagCounts),
	}, nil
}

func sortedTags(counts map[string]int) []domain.TopTagItem {
	tags := make([]domain.TopTagItem, 0, len(counts))
	for tag, count := range counts {
		tags = append(tags, domain.TopTagItem{Tag: tag, Count: count})
	}
	sort.Slice(tags, func(i, j int) bool {
		if tags[i].Count == tags[j].Count {
			return tags[i].Tag < tags[j].Tag
		}
		return tags[i].Count > tags[j].Count
	})
	return tags
}

func (r *StatsRepository) GetActivityHeatmap(ctx context.Context, userID int, days int, tz string) ([]domain.DailyCount, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT
			TO_CHAR(submission_time AT TIME ZONE $1, 'YYYY-MM-DD') AS date,
			SUM(
				CASE
					WHEN rating IS NULL OR rating = 0 THEN 1
					WHEN rating >= 800 AND rating <= 900 THEN 1
					WHEN rating = 1000 THEN 2
					WHEN rating = 1100 THEN 3
					WHEN rating >= 1200 THEN 5
					ELSE 0
				END
			) AS count
		FROM submissions
		WHERE user_id = $2
		  AND submission_time >= CURRENT_TIMESTAMP - ($3 * INTERVAL '1 day')
		GROUP BY 1
		ORDER BY date ASC
	`, tz, userID, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]domain.DailyCount, 0)
	for rows.Next() {
		var d domain.DailyCount
		if err := rows.Scan(&d.Date, &d.Count); err != nil {
			return nil, err
		}
		list = append(list, d)
	}
	return list, rows.Err()
}

func (r *StatsRepository) GetRecentSubmissionCounts(ctx context.Context, userID int, days int, tz string) ([]domain.DailyCount, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT
			TO_CHAR(submission_time AT TIME ZONE $1, 'YYYY-MM-DD') AS date,
			COUNT(*) AS count
		FROM submissions
		WHERE user_id = $2
		  AND submission_time >= CURRENT_TIMESTAMP - ($3 * INTERVAL '1 day')
		GROUP BY 1
		ORDER BY date ASC
	`, tz, userID, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]domain.DailyCount, 0)
	for rows.Next() {
		var d domain.DailyCount
		if err := rows.Scan(&d.Date, &d.Count); err != nil {
			return nil, err
		}
		list = append(list, d)
	}
	return list, rows.Err()
}

func (r *StatsRepository) GetPlatformStats(ctx context.Context) (*domain.PlatformStats, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT u.handle, u.rating, COALESCE(u.rank, 'N/A'), COALESCE(us.total_score, 0), COALESCE(us.count_1200_plus, 0)
		FROM users u
		LEFT JOIN user_stats us ON u.id = us.user_id
		WHERE u.rating IS NOT NULL
		ORDER BY u.rating DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	allUsers := make([]domain.PlatformUserSummary, 0)
	for rows.Next() {
		var item domain.PlatformUserSummary
		if err := rows.Scan(&item.Handle, &item.Rating, &item.Rank, &item.TotalScore, &item.Count1200Plus); err != nil {
			return nil, err
		}
		allUsers = append(allUsers, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var totalUsers, totalSubmissions int
	if err := r.pool.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM users),
			(SELECT COUNT(*) FROM submissions)
	`).Scan(&totalUsers, &totalSubmissions); err != nil {
		return nil, err
	}

	var avgRating *float64
	if err := r.pool.QueryRow(ctx, `SELECT AVG(rating)::float8 FROM users WHERE rating > 0`).Scan(&avgRating); err != nil {
		return nil, err
	}
	avg := 0
	if avgRating != nil {
		avg = int(math.Round(*avgRating))
	}

	return &domain.PlatformStats{
		AllUsers:         allUsers,
		TotalUsers:       totalUsers,
		TotalSubmissions: totalSubmissions,
		AvgRating:        avg,
	}, nil
}
