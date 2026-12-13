package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/zlarosav/trackingcf-backend/internal/domain"
	"github.com/zlarosav/trackingcf-backend/internal/service"
)

type SubmissionsHandler struct {
	subSvc *service.SubmissionService
}

func NewSubmissionsHandler(subSvc *service.SubmissionService) *SubmissionsHandler {
	return &SubmissionsHandler{subSvc: subSvc}
}

func (h *SubmissionsHandler) ListGlobal(c *gin.Context) {
	period := c.DefaultQuery("period", "month")
	sortBy := c.DefaultQuery("sortBy", "submission_time")
	order := c.DefaultQuery("order", "desc")
	platform := c.DefaultQuery("platform", "all")

	limit := 20
	if rawLimit := c.Query("limit"); rawLimit != "" {
		if parsed, err := strconv.Atoi(rawLimit); err == nil && parsed > 0 {
			limit = parsed
		}
	}

	res, err := h.subSvc.GetGlobalLatest(c.Request.Context(), period, sortBy, order, limit, platform)
	if err != nil {
		respondError(c, err, "Error al obtener submissions")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"submissions": res.Submissions,
			"period":      res.Period,
			"total":       res.Total,
			"platform":    res.EffectivePlatform,
			"flags": gin.H{
				"atcoderSubmissions": res.AtCoderSubmissions,
			},
		},
	})
}

func (h *SubmissionsHandler) GetByHandle(c *gin.Context) {
	handle := c.Param("handle")
	filter := domain.SubmissionFilter{
		DateFrom: c.Query("dateFrom"),
		DateTo:   c.Query("dateTo"),
		NoRating: c.Query("noRating") == "true",
		SortBy:   c.DefaultQuery("sortBy", "submission_time"),
		Order:    c.DefaultQuery("order", "desc"),
		Limit:    100,
		Offset:   0,
	}
	if raw := c.Query("ratingMin"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			filter.RatingMin = &v
		}
	}
	if raw := c.Query("ratingMax"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			filter.RatingMax = &v
		}
	}
	if raw := c.Query("limit"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			filter.Limit = v
		}
	}
	if raw := c.Query("offset"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v >= 0 {
			filter.Offset = v
		}
	}

	subs, pagination, err := h.subSvc.GetByUserHandle(c.Request.Context(), handle, filter)
	if err != nil {
		respondError(c, err, "Error al obtener submissions")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"submissions": subs,
			"pagination":  pagination,
		},
	})
}

func (h *SubmissionsHandler) GetStats(c *gin.Context) {
	handle := c.Param("handle")
	stats, err := h.subSvc.GetStatsByUserHandle(c.Request.Context(), handle)
	if err != nil {
		respondError(c, err, "Error al obtener estadísticas")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    stats,
	})
}

func (h *SubmissionsHandler) GetLatest(c *gin.Context) {
	handle := c.Param("handle")
	limit := 10
	if raw := c.Query("limit"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			limit = v
		}
	}
	subs, err := h.subSvc.GetLatestByUserHandle(c.Request.Context(), handle, limit)
	if err != nil {
		respondError(c, err, "Error al obtener últimas submissions")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    subs,
	})
}

func (h *SubmissionsHandler) GetHeatmap(c *gin.Context) {
	handle := c.Param("handle")
	days := 365
	if raw := c.Query("days"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			days = v
		}
	}
	data, err := h.subSvc.GetHeatmapByUserHandle(c.Request.Context(), handle, days)
	if err != nil {
		respondError(c, err, "Error al obtener heatmap")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    data,
	})
}
