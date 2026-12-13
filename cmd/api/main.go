package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/zlarosav/trackingcf-backend/internal/app"
	"github.com/zlarosav/trackingcf-backend/internal/config"
	"github.com/zlarosav/trackingcf-backend/internal/scheduler"
	httpTransport "github.com/zlarosav/trackingcf-backend/internal/transport/http"
	"github.com/zlarosav/trackingcf-backend/internal/transport/http/handler"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		slog.Error("Failed loading config", "error", err)
		os.Exit(1)
	}
	if cfg.JWTSecretIsDefault {
		slog.Warn("JWT_SECRET is not set; using fallback secret (unsafe for production)")
	}

	ctx := context.Background()
	container, err := app.NewContainer(ctx, cfg)
	if err != nil {
		slog.Error("Failed initializing application container", "error", err)
		os.Exit(1)
	}
	defer container.Close()
	slog.Info("PostgreSQL connected successfully", "host", cfg.DBHost, "port", cfg.DBPort, "db", cfg.DBName)

	container.AdminService.EnsureBootstrapAdmin(ctx, cfg.BootstrapAdminUser, cfg.BootstrapAdminPassword)

	sched, err := scheduler.Start(
		cfg.Location,
		container.TrackerService,
		container.StreakService,
		container.ContestService,
		container.NotifService,
		container.UserService,
		container.AdminService,
	)
	if err != nil {
		slog.Error("Failed starting scheduler", "error", err)
		os.Exit(1)
	}
	defer sched.Stop()

	handlers := httpTransport.Handlers{
		Health:        handler.NewHealthHandler(container.UserService),
		Users:         handler.NewUsersHandler(container.UserService),
		Submissions:   handler.NewSubmissionsHandler(container.SubService),
		Contests:      handler.NewContestsHandler(container.ContestService),
		Notifications: handler.NewNotificationsHandler(container.NotifService, container.AuditService),
		Chat:          handler.NewChatHandler(container.ChatService, container.AuditService),
		Admin:         handler.NewAdminHandler(container.AdminService, container.TrackerService, container.AuditService),
		Accounts:      handler.NewAccountsHandler(container.AccountService, container.VerifService, container.AuditService),
	}

	router := httpTransport.NewRouter(cfg, handlers, container.AuditService)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		slog.Info("TrackingCF Go API server starting", "port", cfg.Port, "tz", cfg.Timezone, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("HTTP server error", "error", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	slog.Info("Shutting down server gracefully...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("Graceful shutdown error", "error", err)
	}
	slog.Info("Server stopped")
}
