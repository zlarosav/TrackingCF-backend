package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

const (
	ContextAdminIDKey       = "admin_id"
	ContextAdminUsernameKey = "admin_username"
)

func AuthMiddleware(jwtSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		tokenStr := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
		if authHeader == "" || tokenStr == "" || tokenStr == authHeader && !strings.HasPrefix(authHeader, "Bearer ") {
			if tokenStr == "" || authHeader == "" {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
					"success": false,
					"error":   "Acceso denegado. Token no proporcionado.",
				})
				return
			}
		}

		token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (any, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, jwt.ErrSignatureInvalid
			}
			return []byte(jwtSecret), nil
		})
		if err != nil || !token.Valid {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
				"success": false,
				"error":   "Token inválido.",
			})
			return
		}

		claims, ok := token.Claims.(jwt.MapClaims)
		if !ok {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
				"success": false,
				"error":   "Token inválido.",
			})
			return
		}

		if idFloat, ok := claims["id"].(float64); ok {
			c.Set(ContextAdminIDKey, int(idFloat))
		}
		if uname, ok := claims["username"].(string); ok {
			c.Set(ContextAdminUsernameKey, uname)
		}

		c.Next()
	}
}
