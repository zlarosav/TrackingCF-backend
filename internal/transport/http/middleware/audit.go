package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/zlarosav/trackingcf-backend/internal/domain"
	"github.com/zlarosav/trackingcf-backend/internal/service"
)

func ClientIP(c *gin.Context) string {
	if xff := c.GetHeader("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		if len(parts) > 0 && strings.TrimSpace(parts[0]) != "" {
			return strings.TrimSpace(parts[0])
		}
	}
	return c.ClientIP()
}

func AuditMiddleware(auditSvc *service.AuditService) gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := ClientIP(c)
		ua := c.GetHeader("User-Agent")
		if ua == "" {
			ua = "Unknown"
		}
		endpoint := c.Request.URL.RequestURI()
		method := c.Request.Method

		c.Next()

		if auditSvc != nil && strings.HasPrefix(endpoint, "/api") {
			var adminID *int
			if val, exists := c.Get(ContextAdminIDKey); exists {
				if id, ok := val.(int); ok {
					adminID = &id
				}
			}
			auditSvc.LogActionAsync(domain.AuditEntry{
				AdminID:   adminID,
				Action:    method + "_REQUEST",
				Details:   map[string]string{"endpoint": endpoint},
				IP:        ip,
				UserAgent: ua,
			})
		}
	}
}
