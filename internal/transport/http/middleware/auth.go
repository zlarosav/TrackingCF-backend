package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

const (
	ContextAdminIDKey         = "admin_id"
	ContextAdminUsernameKey   = "admin_username"
	ContextAccountIDKey       = "account_id"
	ContextAccountUsernameKey = "account_username"
)

type AccountAdminChecker func(ctx context.Context, accountID int) (bool, error)

func parseBearerClaims(c *gin.Context, jwtSecret string) (jwt.MapClaims, bool) {
	authHeader := c.GetHeader("Authorization")
	tokenStr := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	if authHeader == "" || tokenStr == "" {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
			"success": false,
			"error":   "Acceso denegado. Token no proporcionado.",
		})
		return nil, false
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
		return nil, false
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error":   "Token inválido.",
		})
		return nil, false
	}
	return claims, true
}

// AuthMiddleware protects /api/admin/* endpoints.
// It authorizes registered user accounts whose is_admin flag is verified live in PostgreSQL,
// rejecting regular non-admin user tokens with 403 Forbidden.
func AuthMiddleware(jwtSecret string, isAdminChecker AccountAdminChecker) gin.HandlerFunc {
	return func(c *gin.Context) {
		claims, ok := parseBearerClaims(c, jwtSecret)
		if !ok {
			return
		}

		role, _ := claims["role"].(string)
		switch role {
		case "user":
			idFloat, okID := claims["account_id"].(float64)
			accountID := int(idFloat)
			if !okID || accountID <= 0 || isAdminChecker == nil {
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
					"success": false,
					"error":   "Acceso denegado. Se requieren permisos de administrador.",
				})
				return
			}
			allowed, err := isAdminChecker(c.Request.Context(), accountID)
			if err != nil || !allowed {
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
					"success": false,
					"error":   "Acceso denegado. Se requieren permisos de administrador.",
				})
				return
			}
			c.Set(ContextAccountIDKey, accountID)
			if uname, ok := claims["username"].(string); ok {
				c.Set(ContextAccountUsernameKey, uname)
				c.Set(ContextAdminUsernameKey, uname)
			}
			c.Next()
			return
		case "admin":
			if idFloat, ok := claims["id"].(float64); ok {
				c.Set(ContextAdminIDKey, int(idFloat))
			}
			if uname, ok := claims["username"].(string); ok {
				c.Set(ContextAdminUsernameKey, uname)
			}
			c.Next()
			return
		default:
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"success": false,
				"error":   "Acceso denegado. Se requieren permisos de administrador.",
			})
			return
		}
	}
}

// UserAuthMiddleware protects /api/account/* and /api/chat/* endpoints and requires role == "user".
func UserAuthMiddleware(jwtSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		claims, ok := parseBearerClaims(c, jwtSecret)
		if !ok {
			return
		}
		role, _ := claims["role"].(string)
		if role != "user" {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"success": false,
				"error":   "Token de usuario requerido.",
			})
			return
		}

		idFloat, okID := claims["account_id"].(float64)
		if !okID || int(idFloat) <= 0 {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
				"success": false,
				"error":   "Token inválido.",
			})
			return
		}
		c.Set(ContextAccountIDKey, int(idFloat))
		if uname, ok := claims["username"].(string); ok {
			c.Set(ContextAccountUsernameKey, uname)
		}

		c.Next()
	}
}
