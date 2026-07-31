package admin

import (
	"net/http"

	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
)

type adminNotificationBroadcastRequest struct {
	Title          string `json:"title" binding:"required,min=1"`
	Body           string `json:"body" binding:"required,min=1"`
	Segment        string `json:"segment" binding:"required,oneof=all_clients all_cleaners all_users specific_user"`
	SpecificUserID string `json:"specific_user_id" binding:"omitempty,uuid4"`
}

type adminNotificationHistoryRequest struct {
	Segment string `form:"segment" binding:"omitempty,oneof=all_clients all_cleaners all_users specific_user"`
	Page    int    `form:"page,default=1"`
	Limit   int    `form:"limit,default=20"`
}

func SendAdminNotificationBroadcast(c *gin.Context) {
	var req adminNotificationBroadcastRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	if req.Segment == "specific_user" && req.SpecificUserID == "" {
		utils.BadRequest(c, "specific_user_id is required when segment is specific_user", nil)
		return
	}

	adminID := controllers.GetCurrentUserID(c)
	if adminID == "" {
		utils.Unauthorized(c, "admin identity missing")
		return
	}

	result, err := services.SendAdminNotificationBroadcast(req.Title, req.Body, req.Segment, req.SpecificUserID, adminID)
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "broadcast queued", gin.H{"broadcast_id": result["broadcast_id"], "recipient_count": result["recipient_count"], "segment": result["segment"]})
}

func ListAdminNotificationHistory(c *gin.Context) {
	var req adminNotificationHistoryRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		utils.BadRequest(c, "invalid query parameters", utils.ValidationErrors(err))
		return
	}

	items, meta, err := services.ListAdminNotificationBroadcasts(req.Segment, req.Page, req.Limit)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "notification broadcast history fetched", gin.H{"items": items, "meta": meta})
}
