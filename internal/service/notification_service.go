package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/zlarosav/trackingcf-backend/internal/domain"
	"github.com/zlarosav/trackingcf-backend/internal/repository"
)

type NotificationService struct {
	notifRepo *repository.NotificationRepository
	metaRepo  *repository.MetadataRepository
}

func NewNotificationService(notifRepo *repository.NotificationRepository, metaRepo *repository.MetadataRepository) *NotificationService {
	return &NotificationService{
		notifRepo: notifRepo,
		metaRepo:  metaRepo,
	}
}

func (s *NotificationService) CreateNotification(ctx context.Context, notifType, message string, relatedID, link *string, expireHours int) {
	if expireHours <= 0 {
		expireHours = 24
	}
	if relatedID != nil && *relatedID != "" {
		exists, err := s.notifRepo.ExistsRecent(ctx, notifType, *relatedID)
		if err == nil && exists {
			return
		}
	}
	expiresAt := time.Now().Add(time.Duration(expireHours) * time.Hour)
	if err := s.notifRepo.Create(ctx, notifType, message, relatedID, link, expiresAt); err != nil {
		slog.Error("Error creating notification", "error", err)
		return
	}
	slog.Info("Notification created", "type", notifType, "message", message)
}

func (s *NotificationService) GetActiveNotifications(ctx context.Context, limit int) ([]domain.Notification, error) {
	return s.notifRepo.ListActive(ctx, limit)
}

func (s *NotificationService) SetGlobalBanner(ctx context.Context, message, bannerType string, durationHours int) error {
	if durationHours <= 0 {
		durationHours = 24
	}
	if bannerType == "" {
		bannerType = "info"
	}
	expiresAt := time.Now().UTC().Add(time.Duration(durationHours) * time.Hour).Format(time.RFC3339Nano)
	if err := s.metaRepo.Upsert(ctx, "banner_msg", message); err != nil {
		return err
	}
	if err := s.metaRepo.Upsert(ctx, "banner_type", bannerType); err != nil {
		return err
	}
	return s.metaRepo.Upsert(ctx, "banner_exp", expiresAt)
}

func (s *NotificationService) GetGlobalBanner(ctx context.Context) (*domain.GlobalBanner, error) {
	meta, err := s.metaRepo.GetMultiple(ctx, []string{"banner_msg", "banner_type", "banner_exp"})
	if err != nil {
		return nil, err
	}
	msg := meta["banner_msg"]
	exp := meta["banner_exp"]
	if msg == "" || exp == "" {
		return nil, nil
	}
	expTime, err := time.Parse(time.RFC3339Nano, exp)
	if err != nil {
		expTime, err = time.Parse(time.RFC3339, exp)
		if err != nil {
			return nil, nil
		}
	}
	if expTime.Before(time.Now()) {
		return nil, nil
	}
	bType := meta["banner_type"]
	if bType == "" {
		bType = "info"
	}
	return &domain.GlobalBanner{
		Message:   msg,
		Type:      bType,
		ExpiresAt: exp,
	}, nil
}

func (s *NotificationService) DeleteGlobalBanner(ctx context.Context) error {
	return s.metaRepo.DeleteKeys(ctx, []string{"banner_msg", "banner_type", "banner_exp"})
}
