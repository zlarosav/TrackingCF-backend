package handler

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/zlarosav/trackingcf-backend/internal/service"
)

type ContestsHandler struct {
	contestSvc *service.ContestService
}

func NewContestsHandler(contestSvc *service.ContestService) *ContestsHandler {
	return &ContestsHandler{contestSvc: contestSvc}
}

func (h *ContestsHandler) List(c *gin.Context) {
	contests, lastUpdated, err := h.contestSvc.GetUpcomingContests(c.Request.Context())
	if err != nil {
		respondError(c, err, "Error al obtener contests")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success":     true,
		"data":        contests,
		"lastUpdated": lastUpdated,
	})
}

func (h *ContestsHandler) DispatchSegment(c *gin.Context) {
	if c.Param("platform") != "recent" {
		c.JSON(http.StatusNotFound, gin.H{
			"success": false,
			"error":   "Endpoint no encontrado",
		})
		return
	}

	limit := 25
	if raw := c.Query("limit"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			limit = v
		}
	}
	contests, err := h.contestSvc.GetRecentContestsWithParticipants(c.Request.Context(), limit)
	if err != nil {
		respondError(c, err, "Error al obtener contests recientes")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    contests,
	})
}

func (h *ContestsHandler) GetParticipants(c *gin.Context) {
	platform := strings.ToUpper(c.Param("platform"))
	contestID := c.Param("contestId")
	participants, err := h.contestSvc.GetContestParticipants(c.Request.Context(), contestID, platform)
	if err != nil {
		respondError(c, err, "Error al obtener participantes")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    participants,
		"total":   len(participants),
	})
}
