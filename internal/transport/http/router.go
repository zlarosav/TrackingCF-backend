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
}

func NewRouter(cfg *config.Config, h Handlers, auditSvc *service.AuditService) *gin.Engine {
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

	authMW := middleware.AuthMiddleware(cfg.JWTSecret)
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

	// Audited public / semi-protected routes
	audited := api.Group("")
	audited.Use(auditMW)

	audited.GET("/health", h.Health.Health)
	audited.GET("/meta", h.Health.Meta)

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
