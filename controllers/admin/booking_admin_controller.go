package admin

import (
	"net/http"

	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type adminBookingListRequest struct {
	Status    string `form:"status"`
	ServiceID string `form:"service_id" binding:"omitempty,uuid4"`
	CleanerID string `form:"cleaner_id" binding:"omitempty,uuid4"`
	ClientID  string `form:"client_id" binding:"omitempty,uuid4"`
	DateFrom  string `form:"date_from" binding:"omitempty,datetime=2006-01-02"`
	DateTo    string `form:"date_to" binding:"omitempty,datetime=2006-01-02"`
	Search    string `form:"search"`
	Page      int    `form:"page,default=1"`
	Limit     int    `form:"limit,default=20"`
	Sort      string `form:"sort" binding:"omitempty,oneof=created_at scheduled_date"`
	Order     string `form:"order" binding:"omitempty,oneof=asc desc"`
}

type adminOverrideStatusRequest struct {
	NewStatus string `json:"new_status" binding:"required"`
	Reason    string `json:"reason" binding:"required,min=1"`
}

type adminOverrideCleanerRequest struct {
	CleanerID string `json:"cleaner_id" binding:"required,uuid4"`
	Reason    string `json:"reason" binding:"required,min=1"`
}

type adminForceCancelRequest struct {
	Reason       string `json:"reason" binding:"required,min=1"`
	RefundAmount *int64 `json:"refund_amount" binding:"omitempty,gte=0"`
}

type adminIssueRefundRequest struct {
	Amount int64  `json:"amount" binding:"required,gt=0"`
	Reason string `json:"reason" binding:"required,min=1"`
}

type adminDeleteBookingRequest struct {
	Reason string `json:"reason" binding:"required,min=1"`
}

type adminRequestRefundDetailsRequest struct {
	Reason string `json:"reason" binding:"required,min=1"`
}

func ListAdminBookings(c *gin.Context) {
	var req adminBookingListRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		utils.BadRequest(c, "invalid query parameters", utils.ValidationErrors(err))
		return
	}

	var serviceID, cleanerID, clientID *string
	if req.ServiceID != "" {
		s := req.ServiceID
		serviceID = &s
	}
	if req.CleanerID != "" {
		s := req.CleanerID
		cleanerID = &s
	}
	if req.ClientID != "" {
		s := req.ClientID
		clientID = &s
	}

	items, meta, err := services.ListAdminBookings(req.Status, serviceID, cleanerID, clientID, req.DateFrom, req.DateTo, req.Search, req.Page, req.Limit, req.Sort, req.Order)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "admin bookings fetched", gin.H{"items": items, "meta": meta})
}

func GetAdminBooking(c *gin.Context) {
	bookingID := c.Param("id")
	if _, err := uuid.Parse(bookingID); err != nil {
		utils.BadRequest(c, "invalid booking id", nil)
		return
	}

	detail, err := services.GetAdminBookingDetail(bookingID)
	if err != nil {
		utils.NotFound(c, "booking not found")
		return
	}

	utils.Success(c, http.StatusOK, "admin booking retrieved", detail)
}

func OverrideBookingStatus(c *gin.Context) {
	bookingID := c.Param("id")
	if _, err := uuid.Parse(bookingID); err != nil {
		utils.BadRequest(c, "invalid booking id", nil)
		return
	}

	var req adminOverrideStatusRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	adminID := controllers.GetCurrentUserID(c)
	if adminID == "" {
		utils.Unauthorized(c, "admin identity missing")
		return
	}

	if err := services.OverrideBookingStatus(bookingID, req.NewStatus, req.Reason, adminID); err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "booking status overridden", nil)
}

func OverrideBookingCleaner(c *gin.Context) {
	bookingID := c.Param("id")
	if _, err := uuid.Parse(bookingID); err != nil {
		utils.BadRequest(c, "invalid booking id", nil)
		return
	}

	var req adminOverrideCleanerRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	if err := services.OverrideBookingCleaner(bookingID, req.CleanerID, req.Reason); err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "booking cleaner reassigned", nil)
}

func ForceCancelBooking(c *gin.Context) {
	bookingID := c.Param("id")
	if _, err := uuid.Parse(bookingID); err != nil {
		utils.BadRequest(c, "invalid booking id", nil)
		return
	}

	var req adminForceCancelRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	refund, err := services.ForceCancelBooking(bookingID, req.Reason, req.RefundAmount)
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "booking force cancelled", refund)
}

func IssueBookingRefund(c *gin.Context) {
	bookingID := c.Param("id")
	if _, err := uuid.Parse(bookingID); err != nil {
		utils.BadRequest(c, "invalid booking id", nil)
		return
	}

	var req adminIssueRefundRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	refund, err := services.IssueBookingRefund(bookingID, req.Amount, req.Reason)
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "refund issued", refund)
}

func DeleteBooking(c *gin.Context) {
	bookingID := c.Param("id")
	if _, err := uuid.Parse(bookingID); err != nil {
		utils.BadRequest(c, "invalid booking id", nil)
		return
	}

	var req adminDeleteBookingRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	if err := services.DeleteBooking(bookingID, req.Reason); err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "booking deleted", nil)
}

func RequestBookingRefundDetails(c *gin.Context) {
	bookingID := c.Param("id")
	if _, err := uuid.Parse(bookingID); err != nil {
		utils.BadRequest(c, "invalid booking id", nil)
		return
	}

	var req adminRequestRefundDetailsRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	if err := services.RequestBookingRefundDetails(bookingID, req.Reason); err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "refund details requested", nil)
}
