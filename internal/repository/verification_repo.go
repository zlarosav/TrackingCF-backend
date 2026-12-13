package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zlarosav/trackingcf-backend/internal/domain"
)

type VerificationRepository struct {
	pool *pgxpool.Pool
}

func NewVerificationRepository(pool *pgxpool.Pool) *VerificationRepository {
	return &VerificationRepository{pool: pool}
}

func (r *VerificationRepository) CancelPending(ctx context.Context, accountID int, platform string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE verification_challenges
		SET status = 'cancelled'
		WHERE account_id = $1 AND platform = $2 AND status = 'pending'
	`, accountID, platform)
	return err
}

func (r *VerificationRepository) PickRandomUnusedProblem(ctx context.Context, accountID int, platform string) (*domain.VerificationProblem, error) {
	var p domain.VerificationProblem
	err := r.pool.QueryRow(ctx, `
		SELECT id, platform, contest_id, problem_code, problem_name, problem_url
		FROM verification_problems
		WHERE platform = $1
		  AND enabled = TRUE
		  AND id NOT IN (
			SELECT problem_id FROM verification_challenges WHERE account_id = $2
		  )
		ORDER BY RANDOM()
		LIMIT 1
	`, platform, accountID).Scan(&p.ID, &p.Platform, &p.ContestID, &p.ProblemCode, &p.ProblemName, &p.ProblemURL)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *VerificationRepository) CreateChallenge(ctx context.Context, accountID int, platform, handle string, problem domain.VerificationProblem, expiresAt time.Time) (*domain.VerificationChallenge, error) {
	var ch domain.VerificationChallenge
	err := r.pool.QueryRow(ctx, `
		INSERT INTO verification_challenges (account_id, platform, handle, problem_id, status, expires_at)
		VALUES ($1, $2, $3, $4, 'pending', $5)
		RETURNING id, account_id, platform, handle, problem_id, status, started_at, expires_at, last_checked_at, verified_at
	`, accountID, platform, handle, problem.ID, expiresAt.UTC()).Scan(
		&ch.ID, &ch.AccountID, &ch.Platform, &ch.Handle, &ch.ProblemID,
		&ch.Status, &ch.StartedAt, &ch.ExpiresAt, &ch.LastCheckedAt, &ch.VerifiedAt,
	)
	if err != nil {
		return nil, err
	}
	ch.Problem = problem
	return &ch, nil
}

func (r *VerificationRepository) GetActiveChallenge(ctx context.Context, accountID int, platform string) (*domain.VerificationChallenge, error) {
	var ch domain.VerificationChallenge
	err := r.pool.QueryRow(ctx, `
		SELECT c.id, c.account_id, c.platform, c.handle, c.problem_id, c.status,
		       c.started_at, c.expires_at, c.last_checked_at, c.verified_at,
		       p.id, p.platform, p.contest_id, p.problem_code, p.problem_name, p.problem_url
		FROM verification_challenges c
		INNER JOIN verification_problems p ON p.id = c.problem_id
		WHERE c.account_id = $1 AND c.platform = $2 AND c.status = 'pending'
		ORDER BY c.started_at DESC
		LIMIT 1
	`, accountID, platform).Scan(
		&ch.ID, &ch.AccountID, &ch.Platform, &ch.Handle, &ch.ProblemID, &ch.Status,
		&ch.StartedAt, &ch.ExpiresAt, &ch.LastCheckedAt, &ch.VerifiedAt,
		&ch.Problem.ID, &ch.Problem.Platform, &ch.Problem.ContestID, &ch.Problem.ProblemCode, &ch.Problem.ProblemName, &ch.Problem.ProblemURL,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &ch, nil
}

func (r *VerificationRepository) ListActiveChallenges(ctx context.Context, accountID int) ([]domain.VerificationChallenge, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT c.id, c.account_id, c.platform, c.handle, c.problem_id, c.status,
		       c.started_at, c.expires_at, c.last_checked_at, c.verified_at,
		       p.id, p.platform, p.contest_id, p.problem_code, p.problem_name, p.problem_url
		FROM verification_challenges c
		INNER JOIN verification_problems p ON p.id = c.problem_id
		WHERE c.account_id = $1 AND c.status = 'pending' AND c.expires_at > CURRENT_TIMESTAMP
		ORDER BY c.started_at DESC
	`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]domain.VerificationChallenge, 0)
	for rows.Next() {
		var ch domain.VerificationChallenge
		if err := rows.Scan(
			&ch.ID, &ch.AccountID, &ch.Platform, &ch.Handle, &ch.ProblemID, &ch.Status,
			&ch.StartedAt, &ch.ExpiresAt, &ch.LastCheckedAt, &ch.VerifiedAt,
			&ch.Problem.ID, &ch.Problem.Platform, &ch.Problem.ContestID, &ch.Problem.ProblemCode, &ch.Problem.ProblemName, &ch.Problem.ProblemURL,
		); err != nil {
			return nil, err
		}
		list = append(list, ch)
	}
	return list, rows.Err()
}

func (r *VerificationRepository) TouchLastChecked(ctx context.Context, challengeID int) error {
	_, err := r.pool.Exec(ctx, `UPDATE verification_challenges SET last_checked_at = CURRENT_TIMESTAMP WHERE id = $1`, challengeID)
	return err
}

func (r *VerificationRepository) MarkExpired(ctx context.Context, challengeID int) error {
	_, err := r.pool.Exec(ctx, `UPDATE verification_challenges SET status = 'expired' WHERE id = $1`, challengeID)
	return err
}

func (r *VerificationRepository) MarkVerified(ctx context.Context, challengeID int, verifiedAt time.Time) error {
	_, err := r.pool.Exec(ctx, `UPDATE verification_challenges SET status = 'verified', verified_at = $2 WHERE id = $1`, challengeID, verifiedAt.UTC())
	return err
}
