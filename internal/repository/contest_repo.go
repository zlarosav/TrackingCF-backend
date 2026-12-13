package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zlarosav/trackingcf-backend/internal/domain"
	"github.com/zlarosav/trackingcf-backend/internal/external/codeforces"
)

type ContestRepository struct {
	pool *pgxpool.Pool
}

func NewContestRepository(pool *pgxpool.Pool) *ContestRepository {
	return &ContestRepository{pool: pool}
}

func clampInt32(v int) int {
	const maxInt = 2147483647
	const minInt = -2147483648
	if v > maxInt {
		return maxInt
	}
	if v < minInt {
		return minInt
	}
	return v
}

func (r *ContestRepository) Upsert(ctx context.Context, c domain.ContestInput) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO contests (id, name, type, phase, frozen, "durationSeconds", "startTimeSeconds", "relativeTimeSeconds", platform)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			type = EXCLUDED.type,
			phase = EXCLUDED.phase,
			frozen = EXCLUDED.frozen,
			"durationSeconds" = EXCLUDED."durationSeconds",
			"startTimeSeconds" = EXCLUDED."startTimeSeconds",
			"relativeTimeSeconds" = EXCLUDED."relativeTimeSeconds",
			platform = EXCLUDED.platform
	`, c.ID, c.Name, c.Type, c.Phase, c.Frozen, clampInt32(c.DurationSeconds), clampInt32(c.StartTimeSeconds), clampInt32(c.RelativeTimeSeconds), c.Platform)
	return err
}

func (r *ContestRepository) UpsertProblemsCache(ctx context.Context, id, name string, startTime int, problems json.RawMessage) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO contests (id, name, "startTimeSeconds", problems, platform, created_at)
		VALUES ($1, $2, $3, $4, 'CODEFORCES', CURRENT_TIMESTAMP)
		ON CONFLICT (id) DO UPDATE SET
			problems = EXCLUDED.problems,
			updated_at = CURRENT_TIMESTAMP
	`, id, name, startTime, problems)
	return err
}

func (r *ContestRepository) GetProblemsByIDs(ctx context.Context, ids []string) (map[string]json.RawMessage, error) {
	result := make(map[string]json.RawMessage)
	if len(ids) == 0 {
		return result, nil
	}

	const chunkSize = 50
	for start := 0; start < len(ids); start += chunkSize {
		end := start + chunkSize
		if end > len(ids) {
			end = len(ids)
		}
		chunk := ids[start:end]

		placeholders := make([]string, 0, len(chunk))
		args := make([]any, 0, len(chunk))
		for i, id := range chunk {
			placeholders = append(placeholders, fmt.Sprintf("$%d", i+1))
			args = append(args, id)
		}

		rows, err := r.pool.Query(ctx, `SELECT id, problems FROM contests WHERE id IN (`+strings.Join(placeholders, ",")+`)`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id string
			var problems []byte
			if err := rows.Scan(&id, &problems); err != nil {
				rows.Close()
				return nil, err
			}
			if len(problems) > 0 {
				result[id] = json.RawMessage(problems)
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}

	return result, nil
}

func (r *ContestRepository) ListAllOrdered(ctx context.Context) ([]domain.Contest, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, name, type, phase, frozen, "durationSeconds", "startTimeSeconds", "relativeTimeSeconds", problems, platform, created_at, updated_at
		FROM contests
		ORDER BY "startTimeSeconds" ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]domain.Contest, 0)
	for rows.Next() {
		var c domain.Contest
		var problems []byte
		if err := rows.Scan(
			&c.ID, &c.Name, &c.Type, &c.Phase, &c.Frozen,
			&c.DurationSeconds, &c.StartTimeSeconds, &c.RelativeTimeSeconds,
			&problems, &c.Platform, &c.CreatedAt, &c.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if len(problems) > 0 {
			c.Problems = json.RawMessage(problems)
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

func (r *ContestRepository) ListParticipants(ctx context.Context, contestID, platform string) ([]domain.ContestParticipant, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT
			u.id,
			u.handle,
			u.avatar_url,
			u.rating,
			u.rank,
			u.current_streak,
			u.last_streak_date
		FROM submissions s
		INNER JOIN users u ON u.id = s.user_id
		WHERE s.contest_id = $1
		  AND s.platform = $2
		  AND u.enabled = TRUE
		  AND u.is_hidden = FALSE
		ORDER BY u.rating DESC, u.handle ASC
	`, contestID, platform)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]domain.ContestParticipant, 0)
	for rows.Next() {
		var p domain.ContestParticipant
		if err := rows.Scan(&p.ID, &p.Handle, &p.AvatarURL, &p.Rating, &p.Rank, &p.CurrentStreak, &p.LastStreakDate); err != nil {
			return nil, err
		}
		p.AvatarURL = codeforces.NormalizeAvatarURLPtr(p.AvatarURL)
		list = append(list, p)
	}
	return list, rows.Err()
}

func (r *ContestRepository) ListRecentFinishedWithParticipants(ctx context.Context, limit int) ([]domain.Contest, map[string][]domain.ContestParticipant, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT c.id, c.name, c.type, c.phase, c.frozen, c."durationSeconds", c."startTimeSeconds", c."relativeTimeSeconds", c.problems, c.platform, c.created_at, c.updated_at
		FROM contests c
		WHERE (c."startTimeSeconds" + c."durationSeconds") <= EXTRACT(EPOCH FROM CURRENT_TIMESTAMP)
		  AND EXISTS (
			SELECT 1 FROM submissions s
			INNER JOIN users u ON u.id = s.user_id
			WHERE s.contest_id = c.id AND s.platform = c.platform
			  AND u.enabled = TRUE AND u.is_hidden = FALSE
		  )
		ORDER BY c."startTimeSeconds" DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	contests := make([]domain.Contest, 0)
	for rows.Next() {
		var c domain.Contest
		var problems []byte
		if err := rows.Scan(
			&c.ID, &c.Name, &c.Type, &c.Phase, &c.Frozen,
			&c.DurationSeconds, &c.StartTimeSeconds, &c.RelativeTimeSeconds,
			&problems, &c.Platform, &c.CreatedAt, &c.UpdatedAt,
		); err != nil {
			return nil, nil, err
		}
		if len(problems) > 0 {
			c.Problems = json.RawMessage(problems)
		}
		contests = append(contests, c)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	byContest := make(map[string][]domain.ContestParticipant)
	if len(contests) == 0 {
		return contests, byContest, nil
	}

	placeholders := make([]string, 0, len(contests))
	args := make([]any, 0, len(contests)*2)
	paramIdx := 1
	for _, c := range contests {
		placeholders = append(placeholders, fmt.Sprintf("($%d, $%d)", paramIdx, paramIdx+1))
		paramIdx += 2
		args = append(args, c.ID, c.Platform)
	}

	pRows, err := r.pool.Query(ctx, `
		SELECT s.contest_id, s.platform,
		       u.id, u.handle, u.avatar_url, u.rating, u.rank, u.current_streak, u.last_streak_date
		FROM submissions s
		INNER JOIN users u ON u.id = s.user_id
		WHERE (s.contest_id, s.platform) IN (`+strings.Join(placeholders, ", ")+`)
		  AND u.enabled = TRUE AND u.is_hidden = FALSE
		GROUP BY s.contest_id, s.platform, u.id
		ORDER BY u.rating DESC, u.handle ASC
	`, args...)
	if err != nil {
		return nil, nil, err
	}
	defer pRows.Close()

	for pRows.Next() {
		var cid, plat string
		var p domain.ContestParticipant
		if err := pRows.Scan(&cid, &plat, &p.ID, &p.Handle, &p.AvatarURL, &p.Rating, &p.Rank, &p.CurrentStreak, &p.LastStreakDate); err != nil {
			return nil, nil, err
		}
		p.AvatarURL = codeforces.NormalizeAvatarURLPtr(p.AvatarURL)
		key := plat + ":" + cid
		byContest[key] = append(byContest[key], p)
	}
	return contests, byContest, pRows.Err()
}
