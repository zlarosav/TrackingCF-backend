package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/zlarosav/trackingcf-backend/internal/domain"
	"github.com/zlarosav/trackingcf-backend/internal/service"
)

type AdminHandler struct {
	adminSvc   *service.AdminService
	trackerSvc *service.TrackerService
	auditSvc   *service.AuditService
}

func NewAdminHandler(adminSvc *service.AdminService, trackerSvc *service.TrackerService, auditSvc *service.AuditService) *AdminHandler {
	return &AdminHandler{
		adminSvc:   adminSvc,
		trackerSvc: trackerSvc,
		auditSvc:   auditSvc,
	}
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (h *AdminHandler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Datos inválidos"})
		return
	}

	token, adminID, failReason, err := h.adminSvc.Login(c.Request.Context(), req.Username, req.Password)
	if err != nil {
		if failReason != "" {
			var aid *int
			if adminID > 0 {
				aid = &adminID
			}
			h.auditSvc.LogAction(c.Request.Context(), domain.AuditEntry{
				AdminID:   aid,
				Action:    "LOGIN_FAILED",
				Details:   map[string]string{"username": req.Username, "reason": failReason},
				IP:        clientIP(c),
				UserAgent: userAgent(c),
			})
			respondError(c, err, "Credenciales inválidas")
			return
		}
		respondError(c, err, "Error en el servidor")
		return
	}

	h.auditSvc.LogAction(c.Request.Context(), domain.AuditEntry{
		AdminID:   &adminID,
		Action:    "LOGIN_SUCCESS",
		Details:   map[string]string{"username": req.Username},
		IP:        clientIP(c),
		UserAgent: userAgent(c),
	})

	c.JSON(http.StatusOK, gin.H{"success": true, "token": token})
}

func (h *AdminHandler) GetFeatureFlags(c *gin.Context) {
	enabled, err := h.adminSvc.GetAtCoderFeatureFlag(c.Request.Context())
	if err != nil {
		respondError(c, err, "Error al obtener feature flags")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"atcoderSubmissions": enabled,
		},
	})
}

func (h *AdminHandler) SetAtCoderFlag(c *gin.Context) {
	var body map[string]any
	_ = c.ShouldBindJSON(&body)
	enabled := parseFlexibleFlag(body["enabled"], false)

	if err := h.adminSvc.SetAtCoderFeatureFlag(c.Request.Context(), enabled); err != nil {
		respondError(c, err, "Error al actualizar feature flag")
		return
	}
	h.auditSvc.LogAction(c.Request.Context(), domain.AuditEntry{
		AdminID:   adminIDPtr(c),
		Action:    "TOGGLE_ATCODER_SUBMISSIONS",
		Details:   map[string]bool{"enabled": enabled},
		IP:        clientIP(c),
		UserAgent: userAgent(c),
	})
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"atcoderSubmissions": enabled,
		},
	})
}

func (h *AdminHandler) ListUsers(c *gin.Context) {
	users, err := h.adminSvc.ListUsers(c.Request.Context())
	if err != nil {
		respondError(c, err, "Error al obtener usuarios")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": users})
}

func (h *AdminHandler) DispatchGetUserSegment(c *gin.Context) {
	switch c.Param("handle") {
	case "status-summary":
		summary, err := h.adminSvc.GetStatusSummary(c.Request.Context())
		if err != nil {
			respondError(c, err, "Error al obtener resumen de usuarios")
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "data": summary})
	case "disabled":
		users, err := h.adminSvc.ListDisabledUsers(c.Request.Context())
		if err != nil {
			respondError(c, err, "Error al obtener usuarios deshabilitados")
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "data": users, "total": len(users)})
	default:
		c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "Endpoint no encontrado"})
	}
}

func (h *AdminHandler) DispatchPutUserSegment(c *gin.Context) {
	if c.Param("handle") != "enable-all-disabled" {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "Endpoint no encontrado"})
		return
	}
	affected, err := h.adminSvc.EnableAllDisabled(c.Request.Context())
	if err != nil {
		respondError(c, err, "Error al habilitar usuarios deshabilitados")
		return
	}
	h.auditSvc.LogAction(c.Request.Context(), domain.AuditEntry{
		AdminID:   adminIDPtr(c),
		Action:    "ENABLE_ALL_DISABLED_USERS",
		Details:   map[string]int{"affectedRows": affected},
		IP:        clientIP(c),
		UserAgent: userAgent(c),
	})
	c.JSON(http.StatusOK, gin.H{"success": true, "enabled": affected})
}

type createUserRequest struct {
	Handle         string  `json:"handle"`
	LeetCodeHandle *string `json:"leetcodeHandle"`
	AtCoderHandle  *string `json:"atcoderHandle"`
	CodeChefHandle *string `json:"codechefHandle"`
}

func (h *AdminHandler) CreateUser(c *gin.Context) {
	var req createUserRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Handle) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Handle requerido"})
		return
	}

	res, err := h.adminSvc.CreateTrackedUser(c.Request.Context(), req.Handle, domain.PlatformHandles{
		LeetCodeHandle: req.LeetCodeHandle,
		AtCoderHandle:  req.AtCoderHandle,
		CodeChefHandle: req.CodeChefHandle,
	})
	if err != nil {
		respondError(c, err, "Error al agregar usuario: "+err.Error())
		return
	}

	h.auditSvc.LogAction(c.Request.Context(), domain.AuditEntry{
		AdminID: adminIDPtr(c),
		Action:  "CREATE_USER",
		Details: map[string]any{
			"handle":         res.Handle,
			"userId":         res.UserID,
			"rank":           res.Rank,
			"leetcodeHandle": res.LeetCodeHandle,
			"atcoderHandle":  res.AtCoderHandle,
			"codechefHandle": res.CodeChefHandle,
		},
		IP:        clientIP(c),
		UserAgent: userAgent(c),
	})

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Usuario creado y trackeado exitosamente",
		"data": gin.H{
			"handle":         res.Handle,
			"leetcodeHandle": res.LeetCodeHandle,
			"atcoderHandle":  res.AtCoderHandle,
			"codechefHandle": res.CodeChefHandle,
			"newSubmissions": res.NewSubmissions,
			"streak":         res.Streak,
			"rank":           res.Rank,
			"warnings":       res.Warnings,
		},
	})
}

func (h *AdminHandler) ToggleVisibility(c *gin.Context) {
	handle := c.Param("handle")
	newStatus, err := h.adminSvc.ToggleVisibility(c.Request.Context(), handle)
	if err != nil {
		respondError(c, err, "Error al actualizar visibilidad")
		return
	}
	h.auditSvc.LogAction(c.Request.Context(), domain.AuditEntry{
		AdminID:   adminIDPtr(c),
		Action:    "TOGGLE_VISIBILITY",
		Details:   map[string]any{"handle": handle, "newStatus": newStatus},
		IP:        clientIP(c),
		UserAgent: userAgent(c),
	})
	c.JSON(http.StatusOK, gin.H{"success": true, "is_hidden": newStatus})
}

func (h *AdminHandler) SetEnabled(c *gin.Context) {
	handle := c.Param("handle")
	var body map[string]any
	raw, _ := io.ReadAll(c.Request.Body)
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &body)
	}

	var explicit *bool
	action := "TOGGLE_ENABLED"
	if val, exists := body["enabled"]; exists {
		v := parseFlexibleFlag(val, false)
		explicit = &v
		action = "SET_ENABLED"
	}

	prev, next, err := h.adminSvc.SetEnabled(c.Request.Context(), handle, explicit)
	if err != nil {
		respondError(c, err, "Error al actualizar estado")
		return
	}
	h.auditSvc.LogAction(c.Request.Context(), domain.AuditEntry{
		AdminID:   adminIDPtr(c),
		Action:    action,
		Details:   map[string]any{"handle": handle, "previousStatus": prev, "newStatus": next},
		IP:        clientIP(c),
		UserAgent: userAgent(c),
	})
	c.JSON(http.StatusOK, gin.H{"success": true, "enabled": next})
}

func (h *AdminHandler) ManualTrack(c *gin.Context) {
	handle := c.Param("handle")
	res := h.trackerSvc.TrackUser(c.Request.Context(), handle)
	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": *res.Error})
		return
	}
	h.auditSvc.LogAction(c.Request.Context(), domain.AuditEntry{
		AdminID:   adminIDPtr(c),
		Action:    "MANUAL_TRACK",
		Details:   map[string]any{"handle": handle, "newSubmissions": res.NewSubmissions},
		IP:        clientIP(c),
		UserAgent: userAgent(c),
	})
	c.JSON(http.StatusOK, gin.H{
		"success":        true,
		"handle":         res.Handle,
		"newSubmissions": res.NewSubmissions,
		"error":          res.Error,
	})
}

type renameUserRequest struct {
	NewHandle string `json:"newHandle"`
}

func (h *AdminHandler) RenameUser(c *gin.Context) {
	handle := c.Param("handle")
	var req renameUserRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.NewHandle) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Nuevo handle requerido"})
		return
	}
	if err := h.adminSvc.RenameUser(c.Request.Context(), handle, req.NewHandle); err != nil {
		respondError(c, err, "Error al renombrar usuario")
		return
	}
	h.auditSvc.LogAction(c.Request.Context(), domain.AuditEntry{
		AdminID:   adminIDPtr(c),
		Action:    "RENAME_USER",
		Details:   map[string]string{"oldHandle": handle, "newHandle": req.NewHandle},
		IP:        clientIP(c),
		UserAgent: userAgent(c),
	})
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Usuario renombrado a " + req.NewHandle})
}

type platformHandlesRequest struct {
	LeetCodeHandle *string `json:"leetcodeHandle"`
	AtCoderHandle  *string `json:"atcoderHandle"`
	CodeChefHandle *string `json:"codechefHandle"`
}

func (h *AdminHandler) UpdatePlatformHandles(c *gin.Context) {
	handle := c.Param("handle")
	var req platformHandlesRequest
	_ = c.ShouldBindJSON(&req)

	clean, err := h.adminSvc.UpdatePlatformHandles(c.Request.Context(), handle, domain.PlatformHandles{
		LeetCodeHandle: req.LeetCodeHandle,
		AtCoderHandle:  req.AtCoderHandle,
		CodeChefHandle: req.CodeChefHandle,
	})
	if err != nil {
		respondError(c, err, "Error al actualizar handles de plataformas")
		return
	}
	h.auditSvc.LogAction(c.Request.Context(), domain.AuditEntry{
		AdminID: adminIDPtr(c),
		Action:  "UPDATE_PLATFORM_HANDLES",
		Details: map[string]any{
			"handle":         handle,
			"leetcodeHandle": clean.LeetCodeHandle,
			"atcoderHandle":  clean.AtCoderHandle,
			"codechefHandle": clean.CodeChefHandle,
		},
		IP:        clientIP(c),
		UserAgent: userAgent(c),
	})
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Handles de plataformas actualizados",
		"data": gin.H{
			"handle":         handle,
			"leetcodeHandle": clean.LeetCodeHandle,
			"atcoderHandle":  clean.AtCoderHandle,
			"codechefHandle": clean.CodeChefHandle,
		},
	})
}

func (h *AdminHandler) DeleteUser(c *gin.Context) {
	handle := c.Param("handle")
	if err := h.adminSvc.DeleteUser(c.Request.Context(), handle); err != nil {
		respondError(c, err, "Error al eliminar usuario")
		return
	}
	h.auditSvc.LogAction(c.Request.Context(), domain.AuditEntry{
		AdminID:   adminIDPtr(c),
		Action:    "DELETE_USER",
		Details:   map[string]string{"handle": handle},
		IP:        clientIP(c),
		UserAgent: userAgent(c),
	})
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Usuario eliminado"})
}

func (h *AdminHandler) GetAuditSummary(c *gin.Context) {
	action := c.Query("action")
	data, err := h.auditSvc.GetAuditSummary(c.Request.Context(), action)
	if err != nil {
		respondError(c, err, "Error al obtener resumen de auditoría")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": data})
}

func (h *AdminHandler) GetAuditLogs(c *gin.Context) {
	page := 1
	if raw := c.Query("page"); raw != "" {
		if p, err := strconv.Atoi(raw); err == nil && p > 0 {
			page = p
		}
	}
	limit := 50
	if raw := c.Query("limit"); raw != "" {
		if l, err := strconv.Atoi(raw); err == nil && l > 0 {
			limit = l
		}
	}

	logs, pagination, err := h.auditSvc.GetAuditLogs(c.Request.Context(), domain.AuditLogFilter{
		IP:        c.Query("ip"),
		Action:    c.Query("method"),
		StartDate: c.Query("startDate"),
		EndDate:   c.Query("endDate"),
		Page:      page,
		Limit:     limit,
	})
	if err != nil {
		respondError(c, err, "Error al obtener logs: "+err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success":    true,
		"data":       logs,
		"pagination": pagination,
	})
}

func (h *AdminHandler) Backfill(c *gin.Context) {
	results, err := h.trackerSvc.BackfillAllEnabledUsers(c.Request.Context())
	if err != nil {
		respondError(c, err, err.Error())
		return
	}
	h.auditSvc.LogAction(c.Request.Context(), domain.AuditEntry{
		AdminID:   adminIDPtr(c),
		Action:    "BACKFILL",
		Details:   map[string]any{"results": results},
		IP:        clientIP(c),
		UserAgent: userAgent(c),
	})
	c.JSON(http.StatusOK, gin.H{"success": true, "data": results})
}

func parseFlexibleFlag(val any, fallback bool) bool {
	if val == nil {
		return fallback
	}
	if b, ok := val.(bool); ok {
		return b
	}
	if s, ok := val.(string); ok {
		return service.ParseFlagValue(s)
	}
	return fallback
}
