package middleware

import (
	"net/http"
	"strings"

	"github.com/cleaners/cleannow-backend/config"
	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
)

// AuthMiddleware parses the Authorization Bearer token, validates it,
// and stores user_id and role in the Gin context for use by handlers.
func AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			utils.Fail(c, http.StatusUnauthorized, "missing authorization header", nil)
			c.Abort()
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
			utils.Fail(c, http.StatusUnauthorized, "invalid authorization header format", nil)
			c.Abort()
			return
		}

		token := parts[1]
		claims, err := parseAccessToken(token)
		if err != nil {
			utils.Fail(c, http.StatusUnauthorized, "invalid or expired token", nil)
			c.Abort()
			return
		}

		var user models.User
		if err := database.DB.Select("is_active").First(&user, "id = ?", claims.UserID).Error; err != nil {
			utils.Fail(c, http.StatusUnauthorized, "invalid or expired token", nil)
			c.Abort()
			return
		}
		if !user.IsActive {
			utils.Unauthorized(c, "Account suspended. Contact support.")
			c.Abort()
			return
		}

		// Store in context for downstream handlers
		c.Set("user_id", claims.UserID)
		c.Set("role", claims.Role)

		c.Next()
	}
}

// parseAccessToken validates a JWT access token using the access secret.
func parseAccessToken(tokenStr string) (*services.Claims, error) {
	return services.ParseAccessToken(tokenStr, config.App.JWTAccessSecret)
}
