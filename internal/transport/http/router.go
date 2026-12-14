package http

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/zlarosav/trackingcf-backend/internal/config"
	"github.com/zlarosav/trackingcf-backend/internal/service"
	"github.com/zlarosav/trackingcf-backend/internal/transport/http/handler"
	"github.com/zlarosav/trackingcf-backend/internal/transport/http/middleware"
)

type Handlers struct {
	Health        *handler.HealthHandler
	Users         *handler.UsersHandler
	Submissions   *handler.SubmissionsHandler
	Contests      *handler.ContestsHandler
	Notifications *handler.NotificationsHandler
	Chat          *handler.ChatHandler
	Admin         *handler.AdminHandler
	Accounts      *handler.AccountsHandler
}

func NewRouter(cfg *config.Config, h Handlers, auditSvc *service.AuditService, isAdminChecker middleware.AccountAdminChecker) *gin.Engine {
	if cfg.Env == "production" {
		gin.SetMode(gin.ReleaseMode)
	} else {
		gin.SetMode(gin.DebugMode)
	}

	r := gin.New()
	r.Use(gin.CustomRecovery(func(c *gin.Context, _ any) {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"error":   "Error interno del servidor",
		})
	}))
	r.Use(middleware.CORSMiddleware(cfg.AllowedOrigins, cfg.AllowCloudflarePages))
	r.Use(middleware.RequestLogger())

	authMW := middleware.AuthMiddleware(cfg.JWTSecret, isAdminChecker)
	userAuthMW := middleware.UserAuthMiddleware(cfg.JWTSecret)
	auditMW := middleware.AuditMiddleware(auditSvc)

	api := r.Group("/api")

	// Admin routes (registered before global /api audit middleware, matching Express mounting order)
	admin := api.Group("/admin")
	admin.POST("/login", h.Admin.Login)

	adminProtected := admin.Group("")
	adminProtected.Use(authMW)
	adminProtected.GET("/feature-flags", h.Admin.GetFeatureFlags)
	adminProtected.PUT("/feature-flags/atcoder-submissions", h.Admin.SetAtCoderFlag)
	adminProtected.GET("/users", h.Admin.ListUsers)
	adminProtected.GET("/users/:handle", h.Admin.DispatchGetUserSegment)
	adminProtected.PUT("/users/:handle", h.Admin.DispatchPutUserSegment)
	adminProtected.POST("/users", h.Admin.CreateUser)
	adminProtected.PUT("/users/:handle/visibility", h.Admin.ToggleVisibility)
	adminProtected.PUT("/users/:handle/enable", h.Admin.SetEnabled)
	adminProtected.POST("/users/:handle/track", h.Admin.ManualTrack)
	adminProtected.PUT("/users/:handle/rename", h.Admin.RenameUser)
	adminProtected.PUT("/users/:handle/platform-handles", h.Admin.UpdatePlatformHandles)
	adminProtected.DELETE("/users/:handle", h.Admin.DeleteUser)
	adminProtected.GET("/audit-summary", h.Admin.GetAuditSummary)
	adminProtected.GET("/audit-logs", h.Admin.GetAuditLogs)
	adminProtected.POST("/backfill", h.Admin.Backfill)
	adminProtected.GET("/accounts", h.Accounts.AdminListAccounts)
	adminProtected.POST("/accounts/:id/approve-tracking", h.Accounts.AdminApproveTracking)
	adminProtected.POST("/accounts/:id/reject-tracking", h.Accounts.AdminRejectTracking)
	adminProtected.PUT("/accounts/:id/admin-role", h.Accounts.AdminSetAdminRole)

	// User account authentication (public)
	authGroup := api.Group("/auth")
	authGroup.POST("/register", h.Accounts.Register)
	authGroup.POST("/login", h.Accounts.Login)

	// User account self-service & handle verification (protected by user JWT)
	accountGroup := api.Group("/account")
	accountGroup.Use(userAuthMW)
	accountGroup.GET("/me", h.Accounts.GetMe)
	accountGroup.PUT("/profile", h.Accounts.UpdateProfile)
	accountGroup.PUT("/handles/:platform", h.Accounts.UpsertHandle)
	accountGroup.DELETE("/handles/:platform", h.Accounts.DeleteHandle)
	accountGroup.GET("/handles/:platform/verify/active", h.Accounts.GetActiveVerification)
	accountGroup.POST("/handles/:platform/verify/start", h.Accounts.StartVerification)
	accountGroup.POST("/handles/:platform/verify/check", h.Accounts.CheckVerification)

	// Audited public / semi-protected routes
	audited := api.Group("")
	audited.Use(auditMW)

	audited.GET("/health", h.Health.Health)
	audited.GET("/meta", h.Health.Meta)
	audited.GET("/profiles/:username", h.Accounts.GetPublicProfile)

	users := audited.Group("/users")
	users.GET("", h.Users.List)
	users.GET("/:handle", h.Users.GetByHandle)
	users.GET("/:handle/rating-history", h.Users.GetRatingHistory)
	users.GET("/:handle/card", h.Users.GetCard)

	submissions := audited.Group("/submissions")
	submissions.GET("", h.Submissions.ListGlobal)
	submissions.GET("/:handle", h.Submissions.GetByHandle)
	submissions.GET("/:handle/stats", h.Submissions.GetStats)
	submissions.GET("/:handle/latest", h.Submissions.GetLatest)
	submissions.GET("/:handle/heatmap", h.Submissions.GetHeatmap)

	contests := audited.Group("/contests")
	contests.GET("", h.Contests.List)
	contests.GET("/:platform", h.Contests.DispatchSegment)
	contests.GET("/:platform/:contestId/participants", h.Contests.GetParticipants)

	notifications := audited.Group("/notifications")
	notifications.GET("", h.Notifications.List)
	notifications.POST("", authMW, h.Notifications.Create)
	notifications.POST("/banner", authMW, h.Notifications.SetBanner)
	notifications.DELETE("/banner", authMW, h.Notifications.DeleteBanner)

	chat := audited.Group("/chat")
	chat.Use(userAuthMW)
	chat.GET("/quota", h.Chat.GetQuota)
	chat.POST("/message", h.Chat.PostMessage)
	chat.GET("/history/:sessionId", h.Chat.GetHistory)
	chat.POST("/reset", h.Chat.Reset)

	r.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{
			"success": false,
			"error":   "Endpoint no encontrado",
		})
	})

	return r
}
