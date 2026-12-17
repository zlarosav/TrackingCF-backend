package handler

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/zlarosav/trackingcf-backend/internal/domain"
	"github.com/zlarosav/trackingcf-backend/internal/service"
)

type ChatHandler struct {
	chatSvc  *service.ChatService
	auditSvc *service.AuditService
}

func NewChatHandler(chatSvc *service.ChatService, auditSvc *service.AuditService) *ChatHandler {
	return &ChatHandler{chatSvc: chatSvc, auditSvc: auditSvc}
}

type chatMessageRequest struct {
	SessionID string `json:"sessionId"`
	Handle    string `json:"handle"`
	Message   string `json:"message"`
}

func (h *ChatHandler) GetQuota(c *gin.Context) {
	accountID := accountIDFromContext(c)
	quota := h.chatSvc.GetQuota(accountID, time.Now())
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"quota":   quota,
	})
}

func (h *ChatHandler) PostMessage(c *gin.Context) {
	accountID := accountIDFromContext(c)
	var req chatMessageRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.SessionID == "" || req.Message == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Faltan campos requeridos"})
		return
	}

	ip := clientIP(c)
	reply, quota, err := h.chatSvc.ProcessMessage(c.Request.Context(), accountID, req.SessionID, req.Handle, req.Message)
	if err != nil {
		respondError(c, err, err.Error())
		return
	}

	preview := req.Message
	if len(preview) > 200 {
		preview = preview[:200] + "..."
	}
	h.auditSvc.LogAction(c.Request.Context(), domain.AuditEntry{
		AdminID: nil,
		Action:  "CHAT_QUERY",
		Details: map[string]any{
			"accountId": accountID,
			"handle":    req.Handle,
			"sessionId": req.SessionID,
			"message":   preview,
		},
		IP:        ip,
		UserAgent: userAgent(c),
	})

	c.JSON(http.StatusOK, gin.H{
		"success":     true,
		"response":    reply.Reply,
		"suggestions": reply.Suggestions,
		"quota":       quota,
	})
}

func (h *ChatHandler) GetHistory(c *gin.Context) {
	accountID := accountIDFromContext(c)
	sessionID := c.Param("sessionId")
	var handle *string
	if h, ok := c.GetQuery("handle"); ok {
		handle = &h
	}
	history, err := h.chatSvc.GetHistory(c.Request.Context(), accountID, sessionID, handle)
	if err != nil {
		respondError(c, err, err.Error())
		return
	}
	quota := h.chatSvc.GetQuota(accountID, time.Now())
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"history": history,
		"quota":   quota,
	})
}

type chatResetRequest struct {
	SessionID string  `json:"sessionId"`
	Handle    *string `json:"handle"`
}

func (h *ChatHandler) Reset(c *gin.Context) {
	var req chatResetRequest
	_ = c.ShouldBindJSON(&req)
	if req.SessionID != "" {
		if err := h.chatSvc.ClearHistory(c.Request.Context(), accountIDFromContext(c), req.SessionID, req.Handle); err != nil {
			respondError(c, err, err.Error())
			return
		}
	}
	buf := make([]byte, 10)
	_, _ = rand.Read(buf)
	c.JSON(http.StatusOK, gin.H{
		"success":      true,
		"message":      "Historial del chat reiniciado",
		"newSessionId": fmt.Sprintf("%d_%s", accountIDFromContext(c), hex.EncodeToString(buf)),
	})
}
