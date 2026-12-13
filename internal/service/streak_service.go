package service

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/zlarosav/trackingcf-backend/internal/external/codeforces"
	"github.com/zlarosav/trackingcf-backend/internal/repository"
)

type StreakService struct {
	userRepo *repository.UserRepository
	cfClient *codeforces.Client
	loc      *time.Location
}

func NewStreakService(userRepo *repository.UserRepository, cfClient *codeforces.Client, loc *time.Location) *StreakService {
	return &StreakService{
		userRepo: userRepo,
		cfClient: cfClient,
		loc:      loc,
	}
}

func (s *StreakService) ResetExpiredStreaks(ctx context.Context) error {
	now := time.Now().In(s.loc)
	slog.Info("Checking expired streaks", "time", now.Format("02/01/2006 15:04"), "tz", s.loc.String())

	users, err := s.userRepo.ListUsersWithActiveStreak(ctx)
	if err != nil {
		return err
	}
	if len(users) == 0 {
		slog.Info("No users with active streaks")
		return nil
	}

	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, s.loc)
	resetsCount := 0

	for _, u := range users {
		if u.LastStreakDate == nil || *u.LastStreakDate == "" {
			if err := s.userRepo.UpdateStreak(ctx, u.ID, 0, nil); err != nil {
				slog.Error("Failed resetting streak without date", "handle", u.Handle, "error", err)
				continue
			}
			resetsCount++
			continue
		}

		dateStr := *u.LastStreakDate
		if len(dateStr) > 10 {
			dateStr = dateStr[:10]
		}
		lastDt, err := time.ParseInLocation("2006-01-02", dateStr, s.loc)
		if err != nil {
			continue
		}

		daysSince := int(todayStart.Sub(lastDt).Hours() / 24)
		if daysSince > 1 {
			if err := s.userRepo.UpdateStreak(ctx, u.ID, 0, nil); err != nil {
				slog.Error("Failed resetting expired streak", "handle", u.Handle, "error", err)
				continue
			}
			slog.Info("Streak reset", "handle", u.Handle, "previous", u.CurrentStreak, "daysSince", daysSince)
			resetsCount++
		}
	}

	slog.Info("Streak check completed", "resetCount", resetsCount)
	return nil
}

func (s *StreakService) UpdateUserAvatars(ctx context.Context) error {
	users, err := s.userRepo.ListEnabledUsers(ctx)
	if err != nil {
		return err
	}
	if len(users) == 0 {
		return nil
	}

	updatedCount := 0
	for _, u := range users {
		cfUser, err := s.cfClient.GetUserInfo(ctx, u.Handle)
		if err != nil {
			slog.Warn("Failed fetching avatar info", "handle", u.Handle, "error", err)
		} else {
			rawAvatar := cfUser.Avatar
			if rawAvatar == "" {
				rawAvatar = cfUser.TitlePhoto
			}
			newAvatar := codeforces.NormalizeAvatarURL(rawAvatar)
			currentAvatar := ""
			if u.AvatarURL != nil {
				currentAvatar = *u.AvatarURL
			}
			if newAvatar != "" && newAvatar != currentAvatar {
				if err := s.userRepo.UpdateAvatar(ctx, u.ID, newAvatar); err == nil {
					updatedCount++
				}
			}
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}

	slog.Info("Avatar refresh completed", "updated", updatedCount)
	return nil
}

func (s *StreakService) NormalizeStoredAvatarURLs(ctx context.Context) (int, error) {
	users, err := s.userRepo.ListUsersWithAvatars(ctx)
	if err != nil {
		return 0, err
	}
	updated := 0
	for _, u := range users {
		if u.AvatarURL == nil {
			continue
		}
		norm := codeforces.NormalizeAvatarURL(*u.AvatarURL)
		if norm != "" && norm != strings.TrimSpace(*u.AvatarURL) {
			if err := s.userRepo.UpdateAvatar(ctx, u.ID, norm); err != nil {
				return updated, err
			}
			updated++
		}
	}
	return updated, nil
}
