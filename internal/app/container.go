package app

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zlarosav/trackingcf-backend/internal/config"
	"github.com/zlarosav/trackingcf-backend/internal/database"
	"github.com/zlarosav/trackingcf-backend/internal/external/atcoder"
	"github.com/zlarosav/trackingcf-backend/internal/external/codechef"
	"github.com/zlarosav/trackingcf-backend/internal/external/codeforces"
	"github.com/zlarosav/trackingcf-backend/internal/external/gemini"
	"github.com/zlarosav/trackingcf-backend/internal/external/leetcode"
	"github.com/zlarosav/trackingcf-backend/internal/repository"
	"github.com/zlarosav/trackingcf-backend/internal/service"
)

type Container struct {
	Config          *config.Config
	Pool            *pgxpool.Pool
	UserRepo        *repository.UserRepository
	AccountRepo     *repository.AccountRepository
	UserService     *service.UserService
	SubService      *service.SubmissionService
	StatsService    *service.StatsService
	ContestService  *service.ContestService
	NotifService    *service.NotificationService
	AuditService    *service.AuditService
	TrackerService  *service.TrackerService
	StreakService   *service.StreakService
	ChatService     *service.ChatService
	AdminService    *service.AdminService
	AccountService  *service.AccountService
	VerifService    *service.VerificationService
}

func NewContainer(ctx context.Context, cfg *config.Config) (*Container, error) {
	pool, err := database.NewPool(ctx, cfg)
	if err != nil {
		return nil, err
	}

	userRepo := repository.NewUserRepository(pool)
	subRepo := repository.NewSubmissionRepository(pool)
	statsRepo := repository.NewStatsRepository(pool)
	contestRepo := repository.NewContestRepository(pool)
	notifRepo := repository.NewNotificationRepository(pool)
	auditRepo := repository.NewAuditRepository(pool)
	chatRepo := repository.NewChatRepository(pool)
	adminRepo := repository.NewAdminRepository(pool)
	_ = adminRepo
	metaRepo := repository.NewMetadataRepository(pool)
	accountRepo := repository.NewAccountRepository(pool)
	verifRepo := repository.NewVerificationRepository(pool)

	cfClient := codeforces.NewClient(cfg.CFAPIKey, cfg.CFAPISecret)
	acClient := atcoder.NewClient()
	lcClient := leetcode.NewClient()
	ccClient := codechef.NewClient()
	geminiClient := gemini.NewClient(cfg.GeminiAPIKey, cfg.GeminiModel, cfg.GeminiFallbackModel)

	statsSvc := service.NewStatsService(statsRepo, cfg.Timezone)
	userSvc := service.NewUserService(userRepo, statsRepo, metaRepo, accountRepo, cfg.Location, cfg.Timezone)
	subSvc := service.NewSubmissionService(userRepo, subRepo, statsRepo, metaRepo, cfg.Location, cfg.Timezone)
	notifSvc := service.NewNotificationService(notifRepo, metaRepo)
	auditSvc := service.NewAuditService(auditRepo)
	contestSvc := service.NewContestService(contestRepo, metaRepo, cfClient, acClient, lcClient, ccClient, cfg.Location)
	trackerSvc := service.NewTrackerService(userRepo, subRepo, contestRepo, metaRepo, statsSvc, notifSvc, cfClient, acClient, cfg.Location)
	streakSvc := service.NewStreakService(userRepo, cfClient, cfg.Location)
	chatSvc := service.NewChatService(chatRepo, userRepo, subRepo, accountRepo, statsSvc, geminiClient, cfClient, cfg.Location, service.ChatLimits{
		PerMinute:   cfg.ChatRateLimitPerMin,
		DailyUser:   cfg.ChatDailyLimitUser,
		DailyGlobal: cfg.ChatDailyLimitGlobal,
	})
	adminSvc := service.NewAdminService(accountRepo, userRepo, metaRepo, cfClient, trackerSvc, cfg.JWTSecret, cfg.Location)
	accountSvc := service.NewAccountService(accountRepo, verifRepo, userRepo, adminSvc, cfg.JWTSecret)
	verifSvc := service.NewVerificationService(accountRepo, verifRepo, cfClient, acClient, ccClient, lcClient)

	return &Container{
		Config:         cfg,
		Pool:           pool,
		UserRepo:       userRepo,
		AccountRepo:    accountRepo,
		UserService:    userSvc,
		SubService:     subSvc,
		StatsService:   statsSvc,
		ContestService: contestSvc,
		NotifService:   notifSvc,
		AuditService:   auditSvc,
		TrackerService: trackerSvc,
		StreakService:  streakSvc,
		ChatService:    chatSvc,
		AdminService:   adminSvc,
		AccountService: accountSvc,
		VerifService:   verifSvc,
	}, nil
}

func (c *Container) Close() {
	if c != nil && c.Pool != nil {
		c.Pool.Close()
	}
}
