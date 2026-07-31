package admin

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type adminUserListRequest struct {
	Status string `form:"status" binding:"omitempty,oneof=active suspended"`
	Search string `form:"search"`
	Page   int    `form:"page,default=1"`
	Limit  int    `form:"limit,default=20"`
}

type jsonBool bool

func (b *jsonBool) UnmarshalJSON(data []byte) error {
	if len(data) == 0 || string(data) == "null" {
		*b = false
		return nil
	}

	var parsedBool bool
	if err := json.Unmarshal(data, &parsedBool); err == nil {
		*b = jsonBool(parsedBool)
		return nil
	}

	var parsedString string
	if err := json.Unmarshal(data, &parsedString); err == nil {
		parsed, err := strconv.ParseBool(strings.TrimSpace(strings.ToLower(parsedString)))
		if err != nil {
			return err
		}
		*b = jsonBool(parsed)
		return nil
	}

	return errors.New("invalid boolean value")
}

func (b jsonBool) Bool() bool {
	return bool(b)
}

type adminUserCreateRequest struct {
	Email    string   `json:"email" binding:"required,email"`
	FullName string   `json:"full_name" binding:"required,min=2"`
	Password string   `json:"password" binding:"required,min=8"`
	IsActive jsonBool `json:"is_active"`
}

type adminUserUpdateRequest struct {
	Email    *string   `json:"email" binding:"omitempty,email"`
	FullName *string   `json:"full_name" binding:"omitempty,min=2"`
	Password *string   `json:"password" binding:"omitempty,min=8"`
	IsActive *jsonBool `json:"is_active"`
}

func ListAdminUsers(c *gin.Context) {
	var req adminUserListRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		utils.BadRequest(c, "invalid query parameters", utils.ValidationErrors(err))
		return
	}

	items, meta, err := services.ListAdminUsers(req.Status, req.Search, req.Page, req.Limit)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "admin users fetched", gin.H{"items": items, "meta": meta})
}

func GetAdminUser(c *gin.Context) {
	adminID := c.Param("id")
	if _, err := uuid.Parse(adminID); err != nil {
		utils.BadRequest(c, "invalid admin id", nil)
		return
	}

	detail, err := services.GetAdminUserDetail(adminID)
	if err != nil {
		utils.NotFound(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "admin user retrieved", detail)
}

func CreateAdminUser(c *gin.Context) {
	var req adminUserCreateRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	user, err := services.CreateAdminUser(req.Email, req.FullName, req.Password, req.IsActive.Bool())
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusCreated, "admin user created", gin.H{"id": user.ID, "email": user.Email, "full_name": user.FullName, "is_active": user.IsActive})
}

func UpdateAdminUser(c *gin.Context) {
	adminID := c.Param("id")
	if _, err := uuid.Parse(adminID); err != nil {
		utils.BadRequest(c, "invalid admin id", nil)
		return
	}

	var req adminUserUpdateRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	currentAdminID := controllers.GetCurrentUserID(c)
	if currentAdminID == "" {
		utils.Unauthorized(c, "admin identity missing")
		return
	}

	var isActive *bool
	if req.IsActive != nil {
		value := req.IsActive.Bool()
		isActive = &value
	}

	user, err := services.UpdateAdminUser(adminID, req.Email, req.FullName, req.Password, isActive, currentAdminID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			utils.NotFound(c, err.Error())
			return
		}
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "admin user updated", gin.H{"id": user.ID, "email": user.Email, "full_name": user.FullName, "is_active": user.IsActive})
}

func DeleteAdminUser(c *gin.Context) {
	adminID := c.Param("id")
	if _, err := uuid.Parse(adminID); err != nil {
		utils.BadRequest(c, "invalid admin id", nil)
		return
	}

	currentAdminID := controllers.GetCurrentUserID(c)
	if currentAdminID == "" {
		utils.Unauthorized(c, "admin identity missing")
		return
	}

	err := services.DeleteAdminUser(adminID, currentAdminID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			utils.NotFound(c, err.Error())
			return
		}
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "admin user deleted", nil)
}
