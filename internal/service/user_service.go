package service

import (
	"context"
	"encoding/json"
	"time"

	"github.com/zlarosav/trackingcf-backend/internal/domain"
	"github.com/zlarosav/trackingcf-backend/internal/repository"
)

type UserService struct {
	userRepo    *repository.UserRepository
	statsRepo   *repository.StatsRepository
	metaRepo    *repository.MetadataRepository
	accountRepo *repository.AccountRepository
	loc         *time.Location
	tz          string
}

func NewUserService(
	userRepo *repository.UserRepository,
	statsRepo *repository.StatsRepository,
	metaRepo *repository.MetadataRepository,
	accountRepo *repository.AccountRepository,
	loc *time.Location,
	tz string,
) *UserService {
	return &UserService{
		userRepo:    userRepo,
		statsRepo:   statsRepo,
		metaRepo:    metaRepo,
		accountRepo: accountRepo,
		loc:         loc,
		tz:          tz,
	}
}

func (s *UserService) GetLeaderboard(ctx context.Context, period string) ([]domain.LeaderboardUser, string, error) {
	if period == "" {
		period = "all"
	}
	now := time.Now()
	dateFrom := PeriodStartTime(period, now, s.loc)

	users, err := s.userRepo.FindLeaderboard(ctx, dateFrom)
	if err != nil {
		return nil, "", err
	}
	var verifiedByUser map[int]map[string]bool
	var usernameByUser map[int]string
	if s.accountRepo != nil {
		verifiedByUser, _ = s.accountRepo.GetVerifiedHandlesByTrackedUser(ctx)
		usernameByUser, _ = s.accountRepo.GetAccountUsernamesByTrackedUser(ctx)
	}
	for i := range users {
		users[i].StreakActive = IsStreakActive(users[i].LastStreakDate, users[i].CurrentStreak, now, s.loc)
		if vMap, ok := verifiedByUser[users[i].ID]; ok {
			users[i].CFVerified = vMap["CODEFORCES"]
			users[i].VerifiedHandles = vMap
		}
		if uname, ok := usernameByUser[users[i].ID]; ok && uname != "" {
			uCopy := uname
			users[i].AccountUsername = &uCopy
		}
	}

	lastTrackerRun := "Nunca"
	meta, err := s.metaRepo.GetMultiple(ctx, []string{"last_tracker_run"})
	if err == nil {
		if raw, ok := meta["last_tracker_run"]; ok && raw != "" {
			if parsed, parseErr := time.ParseInLocation("2006-01-02 15:04:05", raw, time.UTC); parseErr == nil {
				lastTrackerRun = parsed.In(s.loc).Format("02/01/2006, 03:04 PM")
			}
		}
	}

	return users, lastTrackerRun, nil
}

func (s *UserService) GetUserByHandle(ctx context.Context, handle string) (*domain.User, error) {
	u, err := s.userRepo.FindByHandle(ctx, handle)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, domain.ErrNotFound("USER_NOT_FOUND", "Usuario no encontrado")
	}
	if !u.Enabled || u.IsHidden {
		return nil, domain.ErrNotFound("USER_UNAVAILABLE", "Usuario no disponible")
	}
	u.StreakActive = IsStreakActive(u.LastStreakDate, u.CurrentStreak, time.Now(), s.loc)
	if s.accountRepo != nil {
		if pub, pErr := s.accountRepo.FindPublicProfileByTrackedUserID(ctx, u.ID); pErr == nil && pub != nil {
			u.AccountProfile = pub
			u.PublicHandles = pub.Handles
			for _, h := range pub.Handles {
				if h.Platform == "CODEFORCES" && h.IsVerified {
					u.CFVerified = true
					break
				}
			}
		}
	}
	return u, nil
}

func (s *UserService) GetRatingHistory(ctx context.Context, handle string) (json.RawMessage, error) {
	raw, found, err := s.userRepo.FindRatingHistory(ctx, handle)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, domain.ErrNotFound("USER_NOT_FOUND", "Usuario no encontrado")
	}
	return raw, nil
}

func (s *UserService) GetUserCard(ctx context.Context, handle string) (*domain.UserCard, error) {
	u, err := s.userRepo.FindVisibleCardByHandle(ctx, handle)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, domain.ErrNotFound("USER_NOT_FOUND", "Usuario no encontrado")
	}

	counts, err := s.statsRepo.GetRecentSubmissionCounts(ctx, u.ID, 7, s.tz)
	if err != nil {
		return nil, err
	}
	countMap := make(map[string]int, len(counts))
	for _, c := range counts {
		countMap[c.Date] = c.Count
	}

	now := time.Now()
	localToday := time.Date(now.In(s.loc).Year(), now.In(s.loc).Month(), now.In(s.loc).Day(), 0, 0, 0, 0, s.loc)
	last7Days := make([]domain.DailyCount, 7)
	for i := 0; i < 7; i++ {
		day := localToday.AddDate(0, 0, -(6 - i)).Format("2006-01-02")
		last7Days[i] = domain.DailyCount{
			Date:  day,
			Count: countMap[day],
		}
	}

	var accUsername *string
	if s.accountRepo != nil {
		if pub, pErr := s.accountRepo.FindPublicProfileByTrackedUserID(ctx, u.ID); pErr == nil && pub != nil && pub.Username != "" {
			uCopy := pub.Username
			accUsername = &uCopy
		}
	}

	return &domain.UserCard{
		Handle:          u.Handle,
		AccountUsername: accUsername,
		AvatarURL:       u.AvatarURL,
		Rating:          u.Rating,
		Rank:            u.Rank,
		CurrentStreak:   u.CurrentStreak,
		StreakActive:    IsStreakActive(u.LastStreakDate, u.CurrentStreak, now, s.loc),
		Last7Days:       last7Days,
	}, nil
}

func (s *UserService) GetMeta(ctx context.Context) (lastTrackerRun *string, lastContestUpdate *string, atcoderEnabled bool, err error) {
	meta, err := s.metaRepo.GetMultiple(ctx, []string{"last_tracker_run", "last_contest_update", FeatureAtCoderSubmissions})
	if err != nil {
		return nil, nil, false, err
	}

	toISO := func(val string) *string {
		if val == "" {
			return nil
		}
		if t, parseErr := time.ParseInLocation("2006-01-02 15:04:05", val, time.UTC); parseErr == nil {
			iso := t.UTC().Format(time.RFC3339Nano)
			return &iso
		}
		return nil
	}

	return toISO(meta["last_tracker_run"]), toISO(meta["last_contest_update"]), ParseFlagValue(meta[FeatureAtCoderSubmissions]), nil
}
