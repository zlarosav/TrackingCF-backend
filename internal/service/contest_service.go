package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/zlarosav/trackingcf-backend/internal/domain"
	"github.com/zlarosav/trackingcf-backend/internal/external/atcoder"
	"github.com/zlarosav/trackingcf-backend/internal/external/codechef"
	"github.com/zlarosav/trackingcf-backend/internal/external/codeforces"
	"github.com/zlarosav/trackingcf-backend/internal/external/leetcode"
	"github.com/zlarosav/trackingcf-backend/internal/repository"
)

type ContestService struct {
	contestRepo *repository.ContestRepository
	metaRepo    *repository.MetadataRepository
	cfClient    *codeforces.Client
	acClient    *atcoder.Client
	lcClient    *leetcode.Client
	ccClient    *codechef.Client
	loc         *time.Location
}

func NewContestService(
	contestRepo *repository.ContestRepository,
	metaRepo *repository.MetadataRepository,
	cfClient *codeforces.Client,
	acClient *atcoder.Client,
	lcClient *leetcode.Client,
	ccClient *codechef.Client,
	loc *time.Location,
) *ContestService {
	return &ContestService{
		contestRepo: contestRepo,
		metaRepo:    metaRepo,
		cfClient:    cfClient,
		acClient:    acClient,
		lcClient:    lcClient,
		ccClient:    ccClient,
		loc:         loc,
	}
}

func (s *ContestService) UpdateContests(ctx context.Context) (int, error) {
	totalCount := 0

	// 1. Codeforces
	if cfContests, err := s.cfClient.GetContestList(ctx, false); err != nil {
		slog.Error("Error updating Codeforces contests", "error", err)
	} else {
		for _, c := range cfContests {
			err := s.contestRepo.Upsert(ctx, domain.ContestInput{
				ID:                  fmt.Sprintf("%d", c.ID),
				Name:                c.Name,
				Type:                c.Type,
				Phase:               c.Phase,
				Frozen:              c.Frozen,
				DurationSeconds:     c.DurationSeconds,
				StartTimeSeconds:    c.StartTimeSeconds,
				RelativeTimeSeconds: c.RelativeTimeSeconds,
				Platform:            "CODEFORCES",
			})
			if err != nil {
				slog.Error("Failed upserting Codeforces contest", "id", c.ID, "error", err)
			}
		}
		totalCount += len(cfContests)
	}

	// 2. LeetCode
	if lcContests, err := s.lcClient.FetchContests(ctx); err != nil {
		slog.Error("Error updating LeetCode contests", "error", err)
	} else {
		for _, c := range lcContests {
			if err := s.contestRepo.Upsert(ctx, c); err != nil {
				slog.Error("Failed upserting LeetCode contest", "id", c.ID, "error", err)
			}
		}
		totalCount += len(lcContests)
	}

	// 3. AtCoder
	if acContests, err := s.acClient.FetchContests(ctx); err != nil {
		slog.Error("Error updating AtCoder contests", "error", err)
	} else {
		for _, c := range acContests {
			if err := s.contestRepo.Upsert(ctx, c); err != nil {
				slog.Error("Failed upserting AtCoder contest", "id", c.ID, "error", err)
			}
		}
		totalCount += len(acContests)
	}

	// 4. CodeChef
	if ccContests, err := s.ccClient.FetchContests(ctx); err != nil {
		slog.Error("Error updating CodeChef contests", "error", err)
	} else {
		for _, c := range ccContests {
			if err := s.contestRepo.Upsert(ctx, c); err != nil {
				slog.Error("Failed upserting CodeChef contest", "id", c.ID, "error", err)
			}
		}
		totalCount += len(ccContests)
	}

	// 5. Update metadata
	nowUTC := time.Now().UTC().Format(time.RFC3339)
	if err := s.metaRepo.Upsert(ctx, "last_contest_update", nowUTC); err != nil {
		slog.Error("Error updating last_contest_update", "error", err)
	}

	slog.Info("Contests updated", "totalCount", totalCount)
	return totalCount, nil
}

func (s *ContestService) GetUpcomingContests(ctx context.Context) ([]domain.Contest, *string, error) {
	contests, err := s.contestRepo.ListAllOrdered(ctx)
	if err != nil {
		return nil, nil, err
	}

	meta, err := s.metaRepo.GetMultiple(ctx, []string{"last_contest_update"})
	var lastUpdated *string
	if err == nil {
		if v := meta["last_contest_update"]; v != "" {
			lastUpdated = normalizeTimestampRFC3339(v)
		}
	}
	return contests, lastUpdated, nil
}

func normalizeTimestampRFC3339(raw string) *string {
	layouts := []string{
		time.RFC3339,
		time.RFC3339Nano,
		"2006-01-02 15:04:05",
		"2006-01-02 15:04:05Z07:00",
	}
	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, raw); err == nil {
			iso := parsed.UTC().Format(time.RFC3339)
			return &iso
		}
	}
	return nil
}

func (s *ContestService) GetUpcomingContestsWithin(ctx context.Context, window time.Duration) ([]domain.Contest, error) {
	all, err := s.contestRepo.ListAllOrdered(ctx)
	if err != nil {
		return nil, err
	}
	nowSec := int(time.Now().Unix())
	maxSec := nowSec + int(window.Seconds())

	filtered := make([]domain.Contest, 0)
	for _, c := range all {
		if c.StartTimeSeconds == nil {
			continue
		}
		phase := ""
		if c.Phase != nil {
			phase = *c.Phase
		}
		if phase == "BEFORE" && *c.StartTimeSeconds >= nowSec && *c.StartTimeSeconds <= maxSec {
			filtered = append(filtered, c)
		}
	}
	return filtered, nil
}

func (s *ContestService) GetContestParticipants(ctx context.Context, contestID, platform string) ([]domain.ContestParticipant, error) {
	rows, err := s.contestRepo.ListParticipants(ctx, contestID, platform)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	for i := range rows {
		rows[i].StreakActive = IsStreakActive(rows[i].LastStreakDate, rows[i].CurrentStreak, now, s.loc)
	}
	return rows, nil
}

func (s *ContestService) GetRecentContestsWithParticipants(ctx context.Context, limit int) ([]domain.RecentContest, error) {
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}

	contests, byContest, err := s.contestRepo.ListRecentFinishedWithParticipants(ctx, limit)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	result := make([]domain.RecentContest, 0, len(contests))
	for _, c := range contests {
		participants := byContest[c.Platform+":"+c.ID]
		for i := range participants {
			participants[i].StreakActive = IsStreakActive(participants[i].LastStreakDate, participants[i].CurrentStreak, now, s.loc)
		}
		totalCount := len(participants)
		preview := participants
		if len(preview) > 4 {
			preview = preview[:4]
		}
		if preview == nil {
			preview = make([]domain.ContestParticipant, 0)
		}
		result = append(result, domain.RecentContest{
			Contest:          c,
			Participants:     preview,
			ParticipantCount: totalCount,
		})
	}
	return result, nil
}
