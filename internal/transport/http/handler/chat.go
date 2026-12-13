package handler

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"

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

func (h *ChatHandler) PostMessage(c *gin.Context) {
	var req chatMessageRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.SessionID == "" || req.Handle == "" || req.Message == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Missing required fields"})
		return
	}

	ip := clientIP(c)
	response, err := h.chatSvc.ProcessMessage(c.Request.Context(), req.SessionID, req.Handle, req.Message, ip)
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
		Details: map[string]string{
			"handle":    req.Handle,
			"sessionId": req.SessionID,
			"message":   preview,
		},
		IP:        ip,
		UserAgent: userAgent(c),
	})

	c.JSON(http.StatusOK, gin.H{
		"success":  true,
		"response": response,
	})
}

func (h *ChatHandler) GetHistory(c *gin.Context) {
	sessionID := c.Param("sessionId")
	history, err := h.chatSvc.GetHistory(c.Request.Context(), sessionID)
	if err != nil {
		respondError(c, err, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"history": history,
	})
}

type chatResetRequest struct {
	SessionID string `json:"sessionId"`
}

func (h *ChatHandler) Reset(c *gin.Context) {
	var req chatResetRequest
	_ = c.ShouldBindJSON(&req)
	if req.SessionID != "" {
		if err := h.chatSvc.ClearHistory(c.Request.Context(), req.SessionID); err != nil {
			respondError(c, err, err.Error())
			return
		}
	}
	buf := make([]byte, 10)
	_, _ = rand.Read(buf)
	c.JSON(http.StatusOK, gin.H{
		"success":      true,
		"message":      "Chat history cleared",
		"newSessionId": hex.EncodeToString(buf),
	})
}
