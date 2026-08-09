package controllers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type submitRefundAccountDetailsRequest struct {
	AccountDetails string `json:"account_details" binding:"required,min=1"`
}

// GetBookingConfig returns the scheduling/pricing rules the booking-creation
// screen needs — no booking ID involved, this is the same for every client.
func GetBookingConfig(c *gin.Context) {
	config, err := services.GetBookingConfig()
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}
	utils.Success(c, http.StatusOK, "booking config fetched", config)
}

// GetCancellationPreview tells the client exactly what cancelling THIS
// booking right now would cost, before they confirm.
func GetCancellationPreview(c *gin.Context) {
	bookingID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.BadRequest(c, "invalid booking id", map[string]string{"id": "must be a valid UUID"})
		return
	}
	clientID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}

	preview, err := services.GetCancellationPreview(clientID, bookingID)
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}
	utils.Success(c, http.StatusOK, "cancellation preview fetched", preview)
}

func GetBookingJobProgress(c *gin.Context) {
	bookingIDParam := c.Param("id")
	bookingID, err := uuid.Parse(bookingIDParam)
	if err != nil {
		utils.BadRequest(c, "invalid booking id", map[string]string{"id": "must be a valid UUID"})
		return
	}

	clientID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	progress, err := services.GetBookingJobProgress(clientID, bookingID)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			utils.NotFound(c, err.Error())
			return
		}
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "job progress fetched", progress)
}

func DisputeBookingTask(c *gin.Context) {
	bookingIDParam := c.Param("id")
	bookingID, err := uuid.Parse(bookingIDParam)
	if err != nil {
		utils.BadRequest(c, "invalid booking id", map[string]string{"id": "must be a valid UUID"})
		return
	}

	var req dto.DisputeTaskRequest
	if !bindJSON(c, &req) {
		return
	}

	clientID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	progress, err := services.DisputeBookingTask(clientID, bookingID, req.ItemKey, req.Reason)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			utils.NotFound(c, err.Error())
			return
		}
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "task flagged for review", progress)
}

func ApproveBookingCompletion(c *gin.Context) {
	bookingIDParam := c.Param("id")
	bookingID, err := uuid.Parse(bookingIDParam)
	if err != nil {
		utils.BadRequest(c, "invalid booking id", map[string]string{"id": "must be a valid UUID"})
		return
	}

	clientID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	if err := services.ApproveBookingCompletion(clientID, bookingID); err != nil {
		if strings.Contains(err.Error(), "not found") {
			utils.NotFound(c, err.Error())
			return
		}
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "completion approved", nil)
}

func GetBookingAvailableExtras(c *gin.Context) {
	bookingIDParam := c.Param("id")
	bookingID, err := uuid.Parse(bookingIDParam)
	if err != nil {
		utils.BadRequest(c, "invalid booking id", map[string]string{"id": "must be a valid UUID"})
		return
	}

	clientID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	extras, err := services.GetBookingAvailableExtras(clientID, bookingID)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			utils.NotFound(c, err.Error())
			return
		}
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "available extras fetched", extras)
}

func CreateBooking(c *gin.Context) {
	var req dto.CreateBookingRequest
	if !bindJSON(c, &req) {
		return
	}

	clientID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	booking, err := services.CreateBooking(clientID, req)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			utils.NotFound(c, err.Error())
			return
		}
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusCreated, "booking created", booking)
}

func CalculateBookingPrice(c *gin.Context) {
	bookingIDParam := c.Param("id")
	bookingID, err := uuid.Parse(bookingIDParam)
	if err != nil {
		utils.BadRequest(c, "invalid booking id", map[string]string{"id": "must be a valid UUID"})
		return
	}

	clientID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	breakdown, err := services.CalculateBookingPrice(clientID, bookingID)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			utils.NotFound(c, err.Error())
			return
		}
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "price calculated", breakdown)
}

func ApplyPromo(c *gin.Context) {
	bookingIDParam := c.Param("id")
	bookingID, err := uuid.Parse(bookingIDParam)
	if err != nil {
		utils.BadRequest(c, "invalid booking id", map[string]string{"id": "must be a valid UUID"})
		return
	}

	var req dto.ApplyPromoRequest
	if !bindJSON(c, &req) {
		return
	}

	clientID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	breakdown, err := services.ApplyPromo(clientID, bookingID, req.PromoCode)
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "promo applied", breakdown)
}

func PayBooking(c *gin.Context) {
	bookingIDParam := c.Param("id")
	bookingID, err := uuid.Parse(bookingIDParam)
	if err != nil {
		utils.BadRequest(c, "invalid booking id", map[string]string{"id": "must be a valid UUID"})
		return
	}

	var req dto.PayBookingRequest
	if !bindJSON(c, &req) {
		return
	}

	paymentMethodID, err := uuid.Parse(req.PaymentMethodID)
	if err != nil {
		utils.BadRequest(c, "invalid payment_method_id", map[string]string{"payment_method_id": "must be a valid UUID"})
		return
	}

	clientID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	booking, err := services.PayBooking(clientID, bookingID, paymentMethodID)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			utils.NotFound(c, err.Error())
			return
		}
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "payment processed", booking)
}

func ListBookings(c *gin.Context) {
	status := c.Query("status")
	pageParam := c.Query("page")
	limitParam := c.Query("limit")

	page := 1
	limit := 20
	if pageParam != "" {
		p, err := strconv.Atoi(pageParam)
		if err != nil || p < 1 {
			utils.BadRequest(c, "invalid page", map[string]string{"page": "must be a positive integer"})
			return
		}
		page = p
	}
	if limitParam != "" {
		l, err := strconv.Atoi(limitParam)
		if err != nil || l < 1 {
			utils.BadRequest(c, "invalid limit", map[string]string{"limit": "must be a positive integer"})
			return
		}
		limit = l
	}

	clientID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	bookings, err := services.ListBookings(clientID, status, page, limit)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "bookings fetched", bookings)
}

func GetBooking(c *gin.Context) {
	bookingIDParam := c.Param("id")
	bookingID, err := uuid.Parse(bookingIDParam)
	if err != nil {
		utils.BadRequest(c, "invalid booking id", map[string]string{"id": "must be a valid UUID"})
		return
	}

	clientID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	booking, err := services.GetBookingDetail(clientID, bookingID)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			utils.NotFound(c, err.Error())
			return
		}
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "booking fetched", booking)
}

func GetBookingTracking(c *gin.Context) {
	bookingIDParam := c.Param("id")
	bookingID, err := uuid.Parse(bookingIDParam)
	if err != nil {
		utils.BadRequest(c, "invalid booking id", map[string]string{"id": "must be a valid UUID"})
		return
	}

	clientID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	tracking, err := services.GetBookingTracking(clientID, bookingID)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			utils.NotFound(c, err.Error())
			return
		}
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "booking tracking fetched", tracking)
}

func ModifyBooking(c *gin.Context) {
	bookingIDParam := c.Param("id")
	bookingID, err := uuid.Parse(bookingIDParam)
	if err != nil {
		utils.BadRequest(c, "invalid booking id", map[string]string{"id": "must be a valid UUID"})
		return
	}

	var req dto.ModifyBookingRequest
	if !bindJSON(c, &req) {
		return
	}

	clientID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	booking, err := services.ModifyBooking(clientID, bookingID, req)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			utils.NotFound(c, err.Error())
			return
		}
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "booking modified", booking)
}

func SubmitRefundAccountDetails(c *gin.Context) {
	bookingIDParam := c.Param("id")
	bookingID, err := uuid.Parse(bookingIDParam)
	if err != nil {
		utils.BadRequest(c, "invalid booking id", map[string]string{"id": "must be a valid UUID"})
		return
	}

	var req submitRefundAccountDetailsRequest
	if !bindJSON(c, &req) {
		return
	}

	clientID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	if err := services.SubmitRefundAccountDetails(clientID, bookingID, req.AccountDetails); err != nil {
		if strings.Contains(err.Error(), "not found") {
			utils.NotFound(c, err.Error())
			return
		}
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "refund account details submitted", nil)
}

func CancelBooking(c *gin.Context) {
	bookingIDParam := c.Param("id")
	bookingID, err := uuid.Parse(bookingIDParam)
	if err != nil {
		utils.BadRequest(c, "invalid booking id", map[string]string{"id": "must be a valid UUID"})
		return
	}

	var req dto.CancelBookingRequest
	if !bindJSON(c, &req) {
		return
	}

	clientID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	refund, err := services.CancelBooking(clientID, bookingID, req.Reason)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			utils.NotFound(c, err.Error())
			return
		}
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "booking cancelled", refund)
}

func ReviewBooking(c *gin.Context) {
	bookingIDParam := c.Param("id")
	bookingID, err := uuid.Parse(bookingIDParam)
	if err != nil {
		utils.BadRequest(c, "invalid booking id", map[string]string{"id": "must be a valid UUID"})
		return
	}

	var req dto.ReviewBookingRequest
	if !bindJSON(c, &req) {
		return
	}

	clientID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	review, err := services.ReviewBooking(clientID, bookingID, req)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			utils.NotFound(c, err.Error())
			return
		}
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusCreated, "review submitted", review)
}
