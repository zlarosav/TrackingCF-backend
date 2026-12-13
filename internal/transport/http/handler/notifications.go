package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/zlarosav/trackingcf-backend/internal/domain"
	"github.com/zlarosav/trackingcf-backend/internal/service"
)

type NotificationsHandler struct {
	notifSvc *service.NotificationService
	auditSvc *service.AuditService
}

func NewNotificationsHandler(notifSvc *service.NotificationService, auditSvc *service.AuditService) *NotificationsHandler {
	return &NotificationsHandler{notifSvc: notifSvc, auditSvc: auditSvc}
}

func (h *NotificationsHandler) List(c *gin.Context) {
	notifs, err := h.notifSvc.GetActiveNotifications(c.Request.Context(), 6)
	if err != nil {
		respondError(c, err, "Internal Server Error")
		return
	}
	banner, err := h.notifSvc.GetGlobalBanner(c.Request.Context())
	if err != nil {
		respondError(c, err, "Internal Server Error")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"notifications": notifs,
			"banner":        banner,
		},
	})
}

type createNotificationRequest struct {
	Message     string  `json:"message"`
	Type        string  `json:"type"`
	RelatedID   *string `json:"related_id"`
	Link        *string `json:"link"`
	ExpireHours int     `json:"expireHours"`
}

func (h *NotificationsHandler) Create(c *gin.Context) {
	var req createNotificationRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Message == "" || req.Type == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Message and type are required"})
		return
	}
	expireHours := req.ExpireHours
	if expireHours <= 0 {
		expireHours = 24
	}
	h.notifSvc.CreateNotification(c.Request.Context(), req.Type, req.Message, req.RelatedID, req.Link, expireHours)
	h.auditSvc.LogAction(c.Request.Context(), domain.AuditEntry{
		AdminID:   adminIDPtr(c),
		Action:    "CREATE_NOTIFICATION",
		Details:   req,
		IP:        clientIP(c),
		UserAgent: userAgent(c),
	})
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Notification created successfully"})
}

type setBannerRequest struct {
	Message  string `json:"message"`
	Type     string `json:"type"`
	Duration int    `json:"duration"`
}

func (h *NotificationsHandler) SetBanner(c *gin.Context) {
	var req setBannerRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Message == "" || req.Type == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Message and type required"})
		return
	}
	duration := req.Duration
	if duration <= 0 {
		duration = 24
	}
	if err := h.notifSvc.SetGlobalBanner(c.Request.Context(), req.Message, req.Type, duration); err != nil {
		respondError(c, err, "Error setting banner")
		return
	}
	h.auditSvc.LogAction(c.Request.Context(), domain.AuditEntry{
		AdminID:   adminIDPtr(c),
		Action:    "SET_GLOBAL_BANNER",
		Details:   req,
		IP:        clientIP(c),
		UserAgent: userAgent(c),
	})
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Banner updated"})
}

func (h *NotificationsHandler) DeleteBanner(c *gin.Context) {
	if err := h.notifSvc.DeleteGlobalBanner(c.Request.Context()); err != nil {
		respondError(c, err, "Error removing banner")
		return
	}
	h.auditSvc.LogAction(c.Request.Context(), domain.AuditEntry{
		AdminID:   adminIDPtr(c),
		Action:    "REMOVE_GLOBAL_BANNER",
		Details:   map[string]any{},
		IP:        clientIP(c),
		UserAgent: userAgent(c),
	})
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Banner removed"})
}
