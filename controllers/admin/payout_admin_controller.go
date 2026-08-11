package admin

import (
	"net/http"

	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type adminPayoutListRequest struct {
	Status    string `form:"status" binding:"omitempty,oneof=pending held processing paid failed"`
	CleanerID string `form:"cleaner_id" binding:"omitempty,uuid4"`
	DateFrom  string `form:"date_from" binding:"omitempty,datetime=2006-01-02"`
	DateTo    string `form:"date_to" binding:"omitempty,datetime=2006-01-02"`
	Page      int    `form:"page,default=1"`
	Limit     int    `form:"limit,default=20"`
}

type adminPayoutReleaseRequest struct {
	Notes string `json:"notes" binding:"omitempty"`
}

type adminPayoutHoldRequest struct {
	Reason string `json:"reason" binding:"required,min=1"`
}

func ListAdminPayouts(c *gin.Context) {
	var req adminPayoutListRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		utils.BadRequest(c, "invalid query parameters", utils.ValidationErrors(err))
		return
	}

	items, meta, err := services.ListAdminPayouts(req.Status, req.CleanerID, req.DateFrom, req.DateTo, req.Page, req.Limit)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "admin payouts fetched", gin.H{"items": items, "meta": meta})
}

func GetAdminPayout(c *gin.Context) {
	payoutID := c.Param("id")
	if _, err := uuid.Parse(payoutID); err != nil {
		utils.BadRequest(c, "invalid payout id", nil)
		return
	}

	detail, err := services.GetAdminPayoutDetail(payoutID)
	if err != nil {
		utils.NotFound(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "admin payout retrieved", detail)
}

func TriggerAllAdminPayouts(c *gin.Context) {
	summary, err := services.TriggerAllAdminPayouts()
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "admin payout trigger-all completed", summary)
}

func ReleaseAdminPayout(c *gin.Context) {
	payoutID := c.Param("id")
	if _, err := uuid.Parse(payoutID); err != nil {
		utils.BadRequest(c, "invalid payout id", nil)
		return
	}

	var req adminPayoutReleaseRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	adminID := controllers.GetCurrentUserID(c)
	if adminID == "" {
		utils.Unauthorized(c, "admin identity missing")
		return
	}

	if err := services.ReleaseAdminPayout(payoutID, req.Notes, adminID); err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "payout released", nil)
}

func HoldAdminPayout(c *gin.Context) {
	payoutID := c.Param("id")
	if _, err := uuid.Parse(payoutID); err != nil {
		utils.BadRequest(c, "invalid payout id", nil)
		return
	}

	var req adminPayoutHoldRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	adminID := controllers.GetCurrentUserID(c)
	if adminID == "" {
		utils.Unauthorized(c, "admin identity missing")
		return
	}

	if err := services.HoldAdminPayout(payoutID, req.Reason, adminID); err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "payout held", nil)
}

func UnholdAdminPayout(c *gin.Context) {
	payoutID := c.Param("id")
	if _, err := uuid.Parse(payoutID); err != nil {
		utils.BadRequest(c, "invalid payout id", nil)
		return
	}

	adminID := controllers.GetCurrentUserID(c)
	if adminID == "" {
		utils.Unauthorized(c, "admin identity missing")
		return
	}

	if err := services.UnholdAdminPayout(payoutID, adminID); err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "payout unheld", nil)
}
