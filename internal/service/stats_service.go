package service

import (
	"context"
	"time"

	"github.com/zlarosav/trackingcf-backend/internal/domain"
	"github.com/zlarosav/trackingcf-backend/internal/repository"
)

type StatsService struct {
	statsRepo *repository.StatsRepository
	tz        string
}

func NewStatsService(statsRepo *repository.StatsRepository, tz string) *StatsService {
	return &StatsService{statsRepo: statsRepo, tz: tz}
}

func CalculateScore(rating *int) int {
	if rating == nil {
		return 1
	}
	r := *rating
	if r >= 800 && r <= 900 {
		return 1
	}
	if r == 1000 {
		return 2
	}
	if r == 1100 {
		return 3
	}
	if r >= 1200 {
		return 5
	}
	return 0
}

func GetRatingCategory(rating *int) string {
	if rating == nil {
		return "no_rating"
	}
	r := *rating
	if r >= 800 && r <= 900 {
		return "800_900"
	}
	if r == 1000 {
		return "1000"
	}
	if r == 1100 {
		return "1100"
	}
	if r >= 1200 {
		return "1200_plus"
	}
	return "other"
}

func (s *StatsService) CalculateUserStats(ctx context.Context, userID int) (domain.UserStats, error) {
	ratings, err := s.statsRepo.ListRatingsByUser(ctx, userID)
	if err != nil {
		return domain.UserStats{}, err
	}

	var stats domain.UserStats
	stats.TotalSubmissions = len(ratings)
	for _, r := range ratings {
		stats.TotalScore += CalculateScore(r)
		switch GetRatingCategory(r) {
		case "no_rating":
			stats.CountNoRating++
		case "800_900":
			stats.Count800_900++
		case "1000":
			stats.Count1000++
		case "1100":
			stats.Count1100++
		case "1200_plus":
			stats.Count1200Plus++
		}
	}

	if err := s.statsRepo.UpsertUserStats(ctx, userID, stats); err != nil {
		return domain.UserStats{}, err
	}
	return stats, nil
}

func (s *StatsService) GetUserDetailedStats(ctx context.Context, userID int) (*domain.DetailedStats, error) {
	return s.statsRepo.GetUserDetailedStats(ctx, userID, s.tz)
}

func (s *StatsService) GetActivityHeatmap(ctx context.Context, userID int, days int) ([]domain.DailyCount, error) {
	if days <= 0 {
		days = 365
	}
	return s.statsRepo.GetActivityHeatmap(ctx, userID, days, s.tz)
}

func (s *StatsService) GetRecentSubmissionCounts(ctx context.Context, userID int, days int) ([]domain.DailyCount, error) {
	if days <= 0 {
		days = 7
	}
	return s.statsRepo.GetRecentSubmissionCounts(ctx, userID, days, s.tz)
}

func (s *StatsService) GetPlatformStats(ctx context.Context) (*domain.PlatformStats, error) {
	return s.statsRepo.GetPlatformStats(ctx)
}

func PeriodStartTime(period string, now time.Time, loc *time.Location) *time.Time {
	if loc == nil {
		loc = time.UTC
	}
	localNow := now.In(loc)
	switch period {
	case "week":
		t := now.Add(-7 * 24 * time.Hour)
		return &t
	case "month":
		t := time.Date(localNow.Year(), localNow.Month(), 1, 0, 0, 0, 0, loc)
		return &t
	case "year":
		t := time.Date(localNow.Year(), 1, 1, 0, 0, 0, 0, loc)
		return &t
	default:
		return nil
	}
}
