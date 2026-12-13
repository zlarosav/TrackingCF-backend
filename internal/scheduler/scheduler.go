package scheduler

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/robfig/cron/v3"
	"github.com/zlarosav/trackingcf-backend/internal/service"
)

type Scheduler struct {
	cron *cron.Cron
}

func Start(
	loc *time.Location,
	trackerSvc *service.TrackerService,
	streakSvc *service.StreakService,
	contestSvc *service.ContestService,
	notifSvc *service.NotificationService,
	userSvc *service.UserService,
	adminSvc *service.AdminService,
) (*Scheduler, error) {
	c := cron.New(cron.WithLocation(loc))

	// 1. Tracking every 30 minutes (:00 and :30), resting between 03:00 and 08:00 local time
	if _, err := c.AddFunc("0,30 * * * *", func() {
		now := time.Now().In(loc)
		hour := now.Hour()
		if hour >= 3 && hour < 8 {
			slog.Info("Scheduled tracking rest window", "time", now.Format("15:04"), "tz", loc.String())
			return
		}
		slog.Info("Running scheduled tracking", "time", now.Format("15:04"))
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
		defer cancel()
		if _, err := trackerSvc.TrackAllUsers(ctx); err != nil {
			slog.Error("Scheduled tracking failed", "error", err)
		}
	}); err != nil {
		return nil, err
	}

	// 2. Daily at 00:00: reset expired streaks and refresh user avatars
	if _, err := c.AddFunc("0 0 * * *", func() {
		slog.Info("Running daily midnight tasks", "tz", loc.String())
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		if err := streakSvc.ResetExpiredStreaks(ctx); err != nil {
			slog.Error("ResetExpiredStreaks failed", "error", err)
		}
		if err := streakSvc.UpdateUserAvatars(ctx); err != nil {
			slog.Error("UpdateUserAvatars failed", "error", err)
		}
	}); err != nil {
		return nil, err
	}

	// 3. Daily at 01:00 AM: sync global contests and update enriched rating history for all users
	if _, err := c.AddFunc("0 1 * * *", func() {
		slog.Info("Running 01:00 AM rating history sync", "tz", loc.String())
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		if _, err := contestSvc.UpdateContests(ctx); err != nil {
			slog.Error("01:00 AM UpdateContests failed", "error", err)
		}
		users, err := adminSvc.ListUsers(ctx)
		if err != nil {
			slog.Error("01:00 AM ListUsers failed", "error", err)
			return
		}
		successCount, errorCount := 0, 0
		for _, u := range users {
			history, hErr := trackerSvc.GetEnrichedRatingHistory(ctx, u.Handle)
			if hErr != nil {
				slog.Error("Failed updating rating history", "handle", u.Handle, "error", hErr)
				errorCount++
			} else if saveErr := userSvc.SaveRatingHistory(ctx, u.ID, history); saveErr != nil {
				slog.Error("Failed saving rating history", "handle", u.Handle, "error", saveErr)
				errorCount++
			} else {
				successCount++
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(500 * time.Millisecond):
			}
		}
		slog.Info("01:00 AM rating history sync completed", "success", successCount, "errors", errorCount)
	}); err != nil {
		return nil, err
	}

	// 4. Daily at 03:00 AM: update contests and create notifications for contests starting within 24h
	if _, err := c.AddFunc("0 3 * * *", func() {
		slog.Info("Running 03:00 AM contests update", "tz", loc.String())
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		if _, err := contestSvc.UpdateContests(ctx); err != nil {
			slog.Error("03:00 AM UpdateContests failed", "error", err)
		}
		upcoming, err := contestSvc.GetUpcomingContestsWithin(ctx, 24*time.Hour)
		if err != nil {
			slog.Error("03:00 AM GetUpcomingContestsWithin failed", "error", err)
			return
		}
		for _, contest := range upcoming {
			if contest.StartTimeSeconds == nil {
				continue
			}
			startStr := time.Unix(int64(*contest.StartTimeSeconds), 0).In(loc).Format("15:04")
			rel := contest.ID
			notifSvc.CreateNotification(
				ctx,
				"CONTEST",
				fmt.Sprintf("🏆 %s comienza hoy a las %s", contest.Name, startStr),
				&rel,
				nil,
				24,
			)
		}
	}); err != nil {
		return nil, err
	}

	c.Start()
	slog.Info("Cron jobs registered", "timezone", loc.String())
	return &Scheduler{cron: c}, nil
}

func (s *Scheduler) Stop() {
	if s != nil && s.cron != nil {
		ctx := s.cron.Stop()
		<-ctx.Done()
	}
}
