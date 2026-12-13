package service

import (
	"context"
	"strings"
	"time"

	"github.com/zlarosav/trackingcf-backend/internal/domain"
	"github.com/zlarosav/trackingcf-backend/internal/repository"
)

const FeatureAtCoderSubmissions = "feature_atcoder_submissions"

func ParseFlagValue(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "on", "enabled":
		return true
	default:
		return false
	}
}

type SubmissionService struct {
	userRepo       *repository.UserRepository
	submissionRepo *repository.SubmissionRepository
	statsRepo      *repository.StatsRepository
	metaRepo       *repository.MetadataRepository
	loc            *time.Location
	tz             string
}

func NewSubmissionService(
	userRepo *repository.UserRepository,
	submissionRepo *repository.SubmissionRepository,
	statsRepo *repository.StatsRepository,
	metaRepo *repository.MetadataRepository,
	loc *time.Location,
	tz string,
) *SubmissionService {
	return &SubmissionService{
		userRepo:       userRepo,
		submissionRepo: submissionRepo,
		statsRepo:      statsRepo,
		metaRepo:       metaRepo,
		loc:            loc,
		tz:             tz,
	}
}

type GlobalSubmissionsResult struct {
	Submissions        []domain.GlobalSubmission
	Period             string
	Total              int
	EffectivePlatform  string
	AtCoderSubmissions bool
}

func (s *SubmissionService) GetGlobalLatest(ctx context.Context, period, sortBy, order string, limit int, requestedPlatform string) (*GlobalSubmissionsResult, error) {
	if period == "" {
		period = "month"
	}
	if sortBy == "" {
		sortBy = "submission_time"
	}
	if order == "" {
		order = "desc"
	}
	if limit <= 0 {
		limit = 20
	}

	meta, err := s.metaRepo.GetMultiple(ctx, []string{FeatureAtCoderSubmissions})
	atcoderEnabled := false
	if err == nil {
		atcoderEnabled = ParseFlagValue(meta[FeatureAtCoderSubmissions])
	}

	reqPlat := strings.ToLower(strings.TrimSpace(requestedPlatform))
	effectivePlatform := "all"
	switch reqPlat {
	case "codeforces":
		effectivePlatform = "codeforces"
	case "atcoder":
		if atcoderEnabled {
			effectivePlatform = "atcoder"
		} else {
			effectivePlatform = "codeforces"
		}
	}

	var platforms []string
	switch effectivePlatform {
	case "codeforces":
		platforms = []string{"CODEFORCES"}
	case "atcoder":
		platforms = []string{"ATCODER"}
	default:
		platforms = []string{"CODEFORCES"}
		if atcoderEnabled {
			platforms = append(platforms, "ATCODER")
		}
	}

	dateFrom := PeriodStartTime(period, time.Now(), s.loc)
	rows, err := s.submissionRepo.FindGlobalLatest(ctx, platforms, dateFrom, sortBy, order, limit)
	if err != nil {
		return nil, err
	}

	return &GlobalSubmissionsResult{
		Submissions:        rows,
		Period:             period,
		Total:              len(rows),
		EffectivePlatform:  effectivePlatform,
		AtCoderSubmissions: atcoderEnabled,
	}, nil
}

func (s *SubmissionService) GetByUserHandle(ctx context.Context, handle string, filter domain.SubmissionFilter) ([]domain.Submission, domain.Pagination, error) {
	user, err := s.userRepo.FindByHandle(ctx, handle)
	if err != nil {
		return nil, domain.Pagination{}, err
	}
	if user == nil {
		return nil, domain.Pagination{}, domain.ErrNotFound("USER_NOT_FOUND", "Usuario no encontrado")
	}

	if filter.Limit <= 0 {
		filter.Limit = 100
	}
	if filter.SortBy == "" {
		filter.SortBy = "submission_time"
	}
	if filter.Order == "" {
		filter.Order = "desc"
	}

	subs, err := s.submissionRepo.FindByUser(ctx, user.ID, filter)
	if err != nil {
		return nil, domain.Pagination{}, err
	}
	total, err := s.submissionRepo.CountByUser(ctx, user.ID, filter)
	if err != nil {
		return nil, domain.Pagination{}, err
	}

	return subs, domain.Pagination{
		Total:   total,
		Limit:   filter.Limit,
		Offset:  filter.Offset,
		HasMore: filter.Offset+len(subs) < total,
	}, nil
}

func (s *SubmissionService) GetStatsByUserHandle(ctx context.Context, handle string) (*domain.DetailedStats, error) {
	user, err := s.userRepo.FindByHandle(ctx, handle)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, domain.ErrNotFound("USER_NOT_FOUND", "Usuario no encontrado")
	}
	return s.statsRepo.GetUserDetailedStats(ctx, user.ID, s.tz)
}

func (s *SubmissionService) GetLatestByUserHandle(ctx context.Context, handle string, limit int) ([]domain.Submission, error) {
	user, err := s.userRepo.FindByHandle(ctx, handle)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, domain.ErrNotFound("USER_NOT_FOUND", "Usuario no encontrado")
	}
	if limit <= 0 {
		limit = 10
	}
	return s.submissionRepo.FindLatestByUser(ctx, user.ID, limit)
}

func (s *SubmissionService) GetHeatmapByUserHandle(ctx context.Context, handle string, days int) ([]domain.DailyCount, error) {
	user, err := s.userRepo.FindByHandle(ctx, handle)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, domain.ErrNotFound("USER_NOT_FOUND", "Usuario no encontrado")
	}
	if days <= 0 {
		days = 365
	}
	return s.statsRepo.GetActivityHeatmap(ctx, user.ID, days, s.tz)
}
