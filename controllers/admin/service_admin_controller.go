package admin

import (
	"encoding/json"
	"net/http"

	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type adminServiceListRequest struct {
	Search         string `form:"search"`
	IncludeDeleted bool   `form:"include_deleted,default=false"`
	Page           int    `form:"page,default=1"`
	Limit          int    `form:"limit,default=20"`
}

type adminServiceCreateRequest struct {
	Name         string  `json:"name" binding:"required,min=1"`
	Description  *string `json:"description"`
	BasePrice    int64   `json:"base_price" binding:"required,gt=0"`
	IconURL      *string `json:"icon_url"`
	Category     *string `json:"category"`
	DisplayOrder *int    `json:"display_order"`
	DeutschName  *string `json:"deutsch_service_name"`
	DeutschDesc  *string `json:"deutsch_description"`
}

type adminServiceUpdateRequest struct {
	Name         *string `json:"name" binding:"omitempty,min=1"`
	Description  *string `json:"description"`
	BasePrice    *int64  `json:"base_price" binding:"omitempty,gt=0"`
	IconURL      *string `json:"icon_url"`
	Category     *string `json:"category"`
	IsActive     *bool   `json:"is_active"`
	DisplayOrder *int    `json:"display_order"`
	DeutschName  *string `json:"deutsch_service_name"`
	DeutschDesc  *string `json:"deutsch_description"`
}

type adminDeleteRequest struct {
	Reason *string `json:"reason"`
}

type adminExtraListRequest struct {
	Search         string `form:"search"`
	ServiceID      string `form:"service_id" binding:"omitempty,uuid4"`
	IncludeDeleted bool   `form:"include_deleted,default=false"`
	Page           int    `form:"page,default=1"`
	Limit          int    `form:"limit,default=20"`
}

type adminExtraCreateRequest struct {
	ServiceID    string  `json:"service_id" binding:"required,uuid4"`
	Name         string  `json:"name" binding:"required,min=1"`
	Description  *string `json:"description"`
	Price        int64   `json:"price" binding:"required,gte=0"`
	DisplayOrder *int    `json:"display_order"`
	DeutschName  *string `json:"deutsch_extra_name"`
}

type adminExtraUpdateRequest struct {
	Name         *string `json:"name" binding:"omitempty,min=1"`
	Description  *string `json:"description"`
	Price        *int64  `json:"price" binding:"omitempty,gte=0"`
	IsActive     *bool   `json:"is_active"`
	DisplayOrder *int    `json:"display_order"`
	DeutschName  *string `json:"deutsch_extra_name"`
}

func ListAdminServices(c *gin.Context) {
	var req adminServiceListRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		utils.BadRequest(c, "invalid query parameters", utils.ValidationErrors(err))
		return
	}

	items, meta, err := services.ListAdminServices(req.Search, req.IncludeDeleted, req.Page, req.Limit)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "admin services fetched", gin.H{"items": items, "meta": meta})
}

func CreateAdminService(c *gin.Context) {
	var req adminServiceCreateRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	item, err := services.CreateAdminService(req.Name, req.Description, req.BasePrice, req.IconURL, req.Category, req.DisplayOrder, req.DeutschName, req.DeutschDesc)
	if err != nil {
		if err.Error() == "service name already exists" {
			utils.Conflict(c, err.Error())
			return
		}
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusCreated, "service created", item)
}

func UpdateAdminService(c *gin.Context) {
	serviceID := c.Param("id")
	if _, err := uuid.Parse(serviceID); err != nil {
		utils.BadRequest(c, "invalid service id", nil)
		return
	}

	var req adminServiceUpdateRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	updateParams := services.ServiceUpdateParams{
		Name:         req.Name,
		Description:  req.Description,
		BasePrice:    req.BasePrice,
		IconURL:      req.IconURL,
		Category:     req.Category,
		IsActive:     req.IsActive,
		DisplayOrder: req.DisplayOrder,
		DeutschName:  req.DeutschName,
		DeutschDesc:  req.DeutschDesc,
	}
	item, err := services.UpdateAdminService(serviceID, updateParams)
	if err != nil {
		if err.Error() == "service name already exists" {
			utils.Conflict(c, err.Error())
			return
		}
		if err.Error() == "service not found" {
			utils.NotFound(c, err.Error())
			return
		}
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "service updated", item)
}

func DeleteAdminService(c *gin.Context) {
	serviceID := c.Param("id")
	if _, err := uuid.Parse(serviceID); err != nil {
		utils.BadRequest(c, "invalid service id", nil)
		return
	}

	var req adminDeleteRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	result, err := services.DeleteAdminService(serviceID, req.Reason)
	if err != nil {
		if err.Error() == "service not found" {
			utils.NotFound(c, err.Error())
			return
		}
		utils.InternalError(c, err.Error())
		return
	}

	if warnings, ok := result["warnings"].([]string); ok && len(warnings) > 0 {
		utils.Success(c, http.StatusOK, "service deleted", result)
		return
	}
	utils.Success(c, http.StatusOK, "service deleted", result)
}

func ListAdminExtras(c *gin.Context) {
	var req adminExtraListRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		utils.BadRequest(c, "invalid query parameters", utils.ValidationErrors(err))
		return
	}

	items, meta, err := services.ListAdminExtras(req.Search, req.ServiceID, req.IncludeDeleted, req.Page, req.Limit)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "admin extras fetched", gin.H{"items": items, "meta": meta})
}

func CreateAdminExtra(c *gin.Context) {
	var req adminExtraCreateRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	item, err := services.CreateAdminExtra(req.ServiceID, req.Name, req.Description, req.Price, req.DisplayOrder, req.DeutschName)
	if err != nil {
		if err.Error() == "service not found" {
			utils.NotFound(c, err.Error())
			return
		}
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusCreated, "extra created", item)
}

func UpdateAdminExtra(c *gin.Context) {
	extraID := c.Param("id")
	if _, err := uuid.Parse(extraID); err != nil {
		utils.BadRequest(c, "invalid extra id", nil)
		return
	}

	var rawBody map[string]interface{}
	if err := c.ShouldBindJSON(&rawBody); err != nil {
		utils.BadRequest(c, "validation failed", utils.ValidationErrors(err))
		return
	}
	if _, exists := rawBody["service_id"]; exists {
		utils.BadRequest(c, "service_id cannot be changed after creation", nil)
		return
	}

	var req adminExtraUpdateRequest
	rawJSON, _ := json.Marshal(rawBody)
	if err := json.Unmarshal(rawJSON, &req); err != nil {
		utils.BadRequest(c, "invalid request body", nil)
		return
	}

	updateParams := services.ExtraUpdateParams{
		Name:         req.Name,
		Description:  req.Description,
		Price:        req.Price,
		IsActive:     req.IsActive,
		DisplayOrder: req.DisplayOrder,
		DeutschName:  req.DeutschName,
	}
	item, err := services.UpdateAdminExtra(extraID, updateParams)
	if err != nil {
		if err.Error() == "extra not found" {
			utils.NotFound(c, err.Error())
			return
		}
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "extra updated", item)
}

func DeleteAdminExtra(c *gin.Context) {
	extraID := c.Param("id")
	if _, err := uuid.Parse(extraID); err != nil {
		utils.BadRequest(c, "invalid extra id", nil)
		return
	}

	var req adminDeleteRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	result, err := services.DeleteAdminExtra(extraID, req.Reason)
	if err != nil {
		if err.Error() == "extra not found" {
			utils.NotFound(c, err.Error())
			return
		}
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "extra deleted", result)
}
