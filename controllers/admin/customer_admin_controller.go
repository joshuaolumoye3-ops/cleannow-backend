package admin

import (
	"net/http"

	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type adminCustomerListRequest struct {
	Status string `form:"status" binding:"omitempty,oneof=active suspended"`
	Search string `form:"search"`
	Page   int    `form:"page,default=1"`
	Limit  int    `form:"limit,default=20"`
}

type adminCustomerMessageRequest struct {
	Title string `json:"title" binding:"required,min=1"`
	Body  string `json:"body" binding:"required,min=1"`
}

type adminCustomerSuspendRequest struct {
	Reason string `json:"reason" binding:"required,min=1"`
}

type adminCustomerUnsuspendRequest struct {
	Notes string `json:"notes" binding:"omitempty"`
}

type adminCustomerDeleteRequest struct {
	Reason string `json:"reason" binding:"required,min=1"`
}

func ListAdminCustomers(c *gin.Context) {
	var req adminCustomerListRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		utils.BadRequest(c, "invalid query parameters", utils.ValidationErrors(err))
		return
	}

	items, meta, err := services.ListAdminCustomers(req.Status, req.Search, req.Page, req.Limit)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "admin customers fetched", gin.H{"items": items, "meta": meta})
}

func GetAdminCustomer(c *gin.Context) {
	customerID := c.Param("id")
	if _, err := uuid.Parse(customerID); err != nil {
		utils.BadRequest(c, "invalid customer id", nil)
		return
	}

	detail, err := services.GetAdminCustomerDetail(customerID)
	if err != nil {
		utils.NotFound(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "admin customer retrieved", detail)
}

func MessageAdminCustomer(c *gin.Context) {
	customerID := c.Param("id")
	if _, err := uuid.Parse(customerID); err != nil {
		utils.BadRequest(c, "invalid customer id", nil)
		return
	}

	var req adminCustomerMessageRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	adminID := controllers.GetCurrentUserID(c)
	if adminID == "" {
		utils.Unauthorized(c, "admin identity missing")
		return
	}

	if err := services.SendAdminCustomerMessage(customerID, adminID, req.Title, req.Body); err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "message sent to customer", nil)
}

func SuspendAdminCustomer(c *gin.Context) {
	customerID := c.Param("id")
	if _, err := uuid.Parse(customerID); err != nil {
		utils.BadRequest(c, "invalid customer id", nil)
		return
	}

	var req adminCustomerSuspendRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	adminID := controllers.GetCurrentUserID(c)
	if adminID == "" {
		utils.Unauthorized(c, "admin identity missing")
		return
	}

	if err := services.SuspendAdminCustomer(customerID, req.Reason, adminID); err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "customer suspended", nil)
}

func UnsuspendAdminCustomer(c *gin.Context) {
	customerID := c.Param("id")
	if _, err := uuid.Parse(customerID); err != nil {
		utils.BadRequest(c, "invalid customer id", nil)
		return
	}

	var req adminCustomerUnsuspendRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	adminID := controllers.GetCurrentUserID(c)
	if adminID == "" {
		utils.Unauthorized(c, "admin identity missing")
		return
	}

	if err := services.UnsuspendAdminCustomer(customerID, req.Notes, adminID); err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "customer unsuspended", nil)
}

func DeleteAdminCustomer(c *gin.Context) {
	customerID := c.Param("id")
	if _, err := uuid.Parse(customerID); err != nil {
		utils.BadRequest(c, "invalid customer id", nil)
		return
	}

	var req adminCustomerDeleteRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	if err := services.DeleteAdminCustomer(customerID, req.Reason); err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "customer deleted", nil)
}
