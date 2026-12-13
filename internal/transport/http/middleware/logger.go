package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
)

func RequestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		reqID := shortRequestID()
		start := time.Now()

		c.Next()

		status := c.Writer.Status()
		duration := time.Since(start)
		tag := "OK"
		if status >= 500 {
			tag = "ERR"
		} else if status >= 400 {
			tag = "WARN"
		} else if status >= 300 {
			tag = "REDIR"
		}

		slog.Info("http_request",
			"reqId", reqID,
			"tag", tag,
			"status", status,
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"ip", ClientIP(c),
			"durationMs", float64(duration.Microseconds())/1000.0,
			"bytes", c.Writer.Size(),
		)
	}
}

func shortRequestID() string {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "00000000"
	}
	return hex.EncodeToString(b)
}
