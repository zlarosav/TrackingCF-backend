package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/zlarosav/trackingcf-backend/internal/domain"
	"github.com/zlarosav/trackingcf-backend/internal/transport/http/middleware"
)

func respondError(c *gin.Context, err error, fallbackMsg string) {
	if appErr, ok := domain.AsAppError(err); ok {
		c.JSON(appErr.StatusCode, gin.H{
			"success": false,
			"error":   appErr.Message,
		})
		return
	}
	msg := fallbackMsg
	if msg == "" && err != nil {
		msg = err.Error()
	}
	c.JSON(http.StatusInternalServerError, gin.H{
		"success": false,
		"error":   msg,
	})
}

func clientIP(c *gin.Context) string {
	return middleware.ClientIP(c)
}

func userAgent(c *gin.Context) string {
	return c.GetHeader("User-Agent")
}

func adminIDPtr(c *gin.Context) *int {
	if val, ok := c.Get(middleware.ContextAdminIDKey); ok {
		if id, okInt := val.(int); okInt {
			return &id
		}
	}
	return nil
}
