package admin

import (
	"net/http"

	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type adminRefundListRequest struct {
	Status   string `form:"status" binding:"omitempty,oneof=pending processed failed rejected"`
	DateFrom string `form:"date_from" binding:"omitempty,datetime=2006-01-02"`
	DateTo   string `form:"date_to" binding:"omitempty,datetime=2006-01-02"`
	Page     int    `form:"page,default=1"`
	Limit    int    `form:"limit,default=20"`
}

type adminRefundApproveRequest struct {
	Notes string `json:"notes" binding:"omitempty"`
	// DeductionPercent: platform fee the admin chooses to keep, 0-100.
	// Omit or send 0 for a full refund to the client (existing default
	// behavior). E.g. 20 on a €200 refund keeps €40 as platform fee and
	// sends the client €160.
	DeductionPercent *float64 `json:"deduction_percentage" binding:"omitempty,gte=0,lte=100"`
}

type adminRefundRejectRequest struct {
	Reason string `json:"reason" binding:"required,min=1"`
}

func ListAdminRefunds(c *gin.Context) {
	var req adminRefundListRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		utils.BadRequest(c, "invalid query parameters", utils.ValidationErrors(err))
		return
	}

	items, meta, err := services.ListAdminRefunds(req.Status, req.DateFrom, req.DateTo, req.Page, req.Limit)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "admin refunds fetched", gin.H{"items": items, "meta": meta})
}

func GetAdminRefund(c *gin.Context) {
	refundID := c.Param("id")
	if _, err := uuid.Parse(refundID); err != nil {
		utils.BadRequest(c, "invalid refund id", nil)
		return
	}

	detail, err := services.GetAdminRefundDetail(refundID)
	if err != nil {
		utils.NotFound(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "admin refund retrieved", detail)
}

func ApproveAdminRefund(c *gin.Context) {
	refundID := c.Param("id")
	if _, err := uuid.Parse(refundID); err != nil {
		utils.BadRequest(c, "invalid refund id", nil)
		return
	}

	var req adminRefundApproveRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	adminID := controllers.GetCurrentUserID(c)
	if adminID == "" {
		utils.Unauthorized(c, "admin identity missing")
		return
	}

	if err := services.ApproveAdminRefund(refundID, req.Notes, adminID, req.DeductionPercent); err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "refund approved", nil)
}

func RejectAdminRefund(c *gin.Context) {
	refundID := c.Param("id")
	if _, err := uuid.Parse(refundID); err != nil {
		utils.BadRequest(c, "invalid refund id", nil)
		return
	}

	var req adminRefundRejectRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	adminID := controllers.GetCurrentUserID(c)
	if adminID == "" {
		utils.Unauthorized(c, "admin identity missing")
		return
	}

	if err := services.RejectAdminRefund(refundID, req.Reason, adminID); err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "refund rejected", nil)
}
