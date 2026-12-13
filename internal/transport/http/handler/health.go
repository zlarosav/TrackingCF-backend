package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/zlarosav/trackingcf-backend/internal/service"
)

type HealthHandler struct {
	userSvc *service.UserService
}

func NewHealthHandler(userSvc *service.UserService) *HealthHandler {
	return &HealthHandler{userSvc: userSvc}
}

func (h *HealthHandler) Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"success":   true,
		"message":   "TrackingCF API is running",
		"timestamp": time.Now().UTC().Format(time.RFC3339Nano),
	})
}

func (h *HealthHandler) Meta(c *gin.Context) {
	lastTrackerRun, lastContestUpdate, atcoderSubmissions, err := h.userSvc.GetMeta(c.Request.Context())
	if err != nil {
		respondError(c, err, "Error al obtener metadata")
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"lastTrackerRun":     lastTrackerRun,
			"lastContestUpdate":  lastContestUpdate,
			"atcoderSubmissions": atcoderSubmissions,
		},
	})
}
