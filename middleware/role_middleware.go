package middleware

import (
	"net/http"

	"github.com/cleaners/cleannow-backend/models"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
)

// RequireRole returns a middleware that checks if the authenticated user's role
// is in the allowed list. Must be placed after AuthMiddleware.
func RequireRole(allowedRoles ...models.Role) gin.HandlerFunc {
	allowedMap := make(map[string]bool)
	for _, r := range allowedRoles {
		allowedMap[string(r)] = true
	}

	return func(c *gin.Context) {
		roleInterface, exists := c.Get("role")
		if !exists {
			utils.Fail(c, http.StatusForbidden, "role not found in context (missing auth middleware?)", nil)
			c.Abort()
			return
		}

		role, ok := roleInterface.(string)
		if !ok {
			utils.Fail(c, http.StatusForbidden, "invalid role type", nil)
			c.Abort()
			return
		}

		if !allowedMap[role] {
			utils.Fail(c, http.StatusForbidden, "insufficient permissions", nil)
			c.Abort()
			return
		}

		c.Next()
	}
}
