package service

import (
	"context"
	"log/slog"
	"math"
	"time"

	"github.com/zlarosav/trackingcf-backend/internal/domain"
	"github.com/zlarosav/trackingcf-backend/internal/repository"
)

type AuditService struct {
	auditRepo *repository.AuditRepository
}

func NewAuditService(auditRepo *repository.AuditRepository) *AuditService {
	return &AuditService{auditRepo: auditRepo}
}

func (s *AuditService) LogAction(ctx context.Context, entry domain.AuditEntry) {
	if err := s.auditRepo.Insert(ctx, entry); err != nil {
		slog.Error("Error saving audit log", "action", entry.Action, "error", err)
	}
}

func (s *AuditService) LogActionAsync(entry domain.AuditEntry) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := s.auditRepo.Insert(ctx, entry); err != nil {
			slog.Error("Audit middleware error", "action", entry.Action, "error", err)
		}
	}()
}

func (s *AuditService) GetAuditSummary(ctx context.Context, actionFilter string) ([]domain.AuditSummaryItem, error) {
	return s.auditRepo.GetSummaryByIP(ctx, actionFilter)
}

func (s *AuditService) GetAuditLogs(ctx context.Context, filter domain.AuditLogFilter) ([]domain.AuditLog, domain.AuditPagination, error) {
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.Limit <= 0 {
		filter.Limit = 50
	}
	logs, total, err := s.auditRepo.FindLogs(ctx, filter)
	if err != nil {
		return nil, domain.AuditPagination{}, err
	}
	totalPages := int(math.Ceil(float64(total) / float64(filter.Limit)))
	return logs, domain.AuditPagination{
		Page:       filter.Page,
		Limit:      filter.Limit,
		Total:      total,
		TotalPages: totalPages,
	}, nil
}
