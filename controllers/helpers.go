package controllers

import (
	"fmt"

	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// bindJSON binds & validates the request body; writes a 400 with field errors on failure.
func bindJSON(c *gin.Context, req interface{}) bool {
	if err := c.ShouldBindJSON(req); err != nil {
		fieldErrs := utils.ValidationErrors(err)
		if len(fieldErrs) > 0 {
			utils.BadRequest(c, "validation failed", fieldErrs)
		} else {
			utils.BadRequest(c, err.Error(), nil)
		}
		return false
	}
	return true
}

// BindJSON is exported so subdirectories within the controllers package can reuse the same validation helper.
func BindJSON(c *gin.Context, req interface{}) bool {
	return bindJSON(c, req)
}

// GetCurrentUserID returns the current authenticated user ID as a string.
func GetCurrentUserID(c *gin.Context) string {
	uid, err := getUserIDFromContext(c)
	if err != nil {
		return ""
	}
	return uid.String()
}

// getUserIDFromContext extracts the user_id string from Gin context and converts to UUID.
func getUserIDFromContext(c *gin.Context) (uuid.UUID, error) {
	raw, ok := c.Get("user_id")
	if !ok {
		return uuid.Nil, fmt.Errorf("user_id missing")
	}

	userIDStr, ok := raw.(string)
	if !ok {
		return uuid.Nil, fmt.Errorf("user_id invalid type")
	}

	return uuid.Parse(userIDStr)
}
