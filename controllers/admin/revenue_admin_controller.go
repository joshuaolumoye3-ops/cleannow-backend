package admin

import (
	"net/http"

	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type adminTransactionListRequest struct {
	Status   string `form:"status" binding:"omitempty,oneof=pending held captured failed refunded"`
	DateFrom string `form:"date_from" binding:"omitempty,datetime=2006-01-02"`
	DateTo   string `form:"date_to" binding:"omitempty,datetime=2006-01-02"`
	Search   string `form:"search"`
	Page     int    `form:"page,default=1"`
	Limit    int    `form:"limit,default=20"`
}

type adminTransactionHoldRequest struct {
	Reason string `json:"reason" binding:"required,min=1"`
}

type adminTransactionRefundRequest struct {
	Amount int64  `json:"amount" binding:"required,gt=0"`
	Reason string `json:"reason" binding:"required,min=1"`
}

type adminRevenueSummaryRequest struct {
	DateFrom string `form:"date_from" binding:"omitempty,datetime=2006-01-02"`
	DateTo   string `form:"date_to" binding:"omitempty,datetime=2006-01-02"`
}

func GetAdminRevenue(c *gin.Context) {
	var req adminRevenueSummaryRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		utils.BadRequest(c, "invalid query parameters", utils.ValidationErrors(err))
		return
	}

	summary, err := services.GetAdminRevenueSummary(req.DateFrom, req.DateTo)
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}
	utils.Success(c, http.StatusOK, "admin revenue summary fetched", summary)
}

func ListAdminTransactions(c *gin.Context) {
	var req adminTransactionListRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		utils.BadRequest(c, "invalid query parameters", utils.ValidationErrors(err))
		return
	}

	items, meta, err := services.ListAdminTransactions(req.Status, req.DateFrom, req.DateTo, req.Search, req.Page, req.Limit)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "admin transactions fetched", gin.H{"items": items, "meta": meta})
}

func GetAdminTransaction(c *gin.Context) {
	transactionID := c.Param("id")
	if _, err := uuid.Parse(transactionID); err != nil {
		utils.BadRequest(c, "invalid transaction id", nil)
		return
	}

	detail, err := services.GetAdminTransactionDetail(transactionID)
	if err != nil {
		utils.NotFound(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "admin transaction retrieved", detail)
}

func ReleaseTransactionPayout(c *gin.Context) {
	transactionID := c.Param("id")
	if _, err := uuid.Parse(transactionID); err != nil {
		utils.BadRequest(c, "invalid transaction id", nil)
		return
	}

	adminID := controllers.GetCurrentUserID(c)
	if adminID == "" {
		utils.Unauthorized(c, "admin identity missing")
		return
	}

	payout, err := services.ReleasePaymentToPayout(transactionID, adminID)
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "payout released", payout)
}

func HoldTransactionPayout(c *gin.Context) {
	transactionID := c.Param("id")
	if _, err := uuid.Parse(transactionID); err != nil {
		utils.BadRequest(c, "invalid transaction id", nil)
		return
	}

	var req adminTransactionHoldRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	adminID := controllers.GetCurrentUserID(c)
	if adminID == "" {
		utils.Unauthorized(c, "admin identity missing")
		return
	}

	if err := services.HoldPaymentForPayout(transactionID, req.Reason, adminID); err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "transaction held for payout", nil)
}

func IssueTransactionRefund(c *gin.Context) {
	transactionID := c.Param("id")
	if _, err := uuid.Parse(transactionID); err != nil {
		utils.BadRequest(c, "invalid transaction id", nil)
		return
	}

	var req adminTransactionRefundRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	adminID := controllers.GetCurrentUserID(c)
	if adminID == "" {
		utils.Unauthorized(c, "admin identity missing")
		return
	}

	refund, err := services.IssuePaymentRefund(transactionID, req.Amount, req.Reason, "admin", nil)
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "refund issued", refund)
}
