package services

import (
	"errors"
	"strings"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	DisputeStatusOpen        = "open"
	DisputeStatusResolved    = "resolved"
	DisputeStatusUnderReview = "under_review"
)

func GetAdminDisputes(ctx *gin.Context, query dto.AdminDisputeListQuery) (interface{}, error) {
	var disputes []models.Dispute
	q := database.DB.Model(&models.Dispute{})

	if query.Status != "" {
		q = q.Where("status = ?", query.Status)
	}

	if query.BookingID != "" {
		bookingID, err := uuid.Parse(query.BookingID)
		if err == nil {
			q = q.Where("booking_id = ?", bookingID)
		}
	}

	if query.RaisedByRole != "" {
		q = q.Where("raised_by_role = ?", query.RaisedByRole)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, err
	}

	if err := q.Order("created_at desc").Limit(query.Limit).Offset(query.Offset).Find(&disputes).Error; err != nil {
		return nil, err
	}

	return gin.H{"total": total, "disputes": disputes}, nil
}

func GetAdminDisputeByID(ctx *gin.Context, disputeID string) (interface{}, error) {
	id, err := uuid.Parse(disputeID)
	if err != nil {
		return nil, errors.New("invalid dispute id")
	}

	var dispute models.Dispute
	if err := database.DB.First(&dispute, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("dispute not found")
		}
		return nil, err
	}

	return dispute, nil
}

func ResolveDispute(ctx *gin.Context, disputeID string, adminID string, body dto.AdminResolveDisputeRequest) (interface{}, error) {
	id, err := uuid.Parse(disputeID)
	if err != nil {
		return nil, errors.New("invalid dispute id")
	}

	var dispute models.Dispute
	if err := database.DB.First(&dispute, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("dispute not found")
		}
		return nil, err
	}

	if dispute.Status == DisputeStatusResolved {
		return nil, errors.New("dispute has already been resolved")
	}

	if body.Outcome == "" {
		return nil, errors.New("resolution outcome is required")
	}

	now := time.Now()
	resolvedByUUID, err := uuid.Parse(adminID)
	if err != nil {
		return nil, errors.New("invalid admin id")
	}

	dispute.Status = DisputeStatusResolved
	dispute.ResolutionOutcome = &body.Outcome
	dispute.ResolutionNotes = body.Notes
	dispute.RefundAmount = body.RefundAmount
	dispute.PayoutAmount = body.PayoutAmount
	dispute.ResolvedByAdminID = &resolvedByUUID
	dispute.ResolvedAt = &now

	if err := database.DB.Save(&dispute).Error; err != nil {
		return nil, err
	}

	return dispute, nil
}

func CreateBookingDispute(ctx *gin.Context, bookingID uuid.UUID, userID uuid.UUID, userRole string, reason string, evidenceURLs []string) (*models.Dispute, error) {
	if strings.TrimSpace(reason) == "" {
		return nil, errors.New("dispute reason cannot be empty")
	}

	var existing models.Dispute
	if err := database.DB.First(&existing, "booking_id = ? AND status != ?", bookingID, DisputeStatusResolved).Error; err == nil {
		return nil, errors.New("an active dispute already exists for this booking")
	} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	evidence := strings.Join(evidenceURLs, ",")
	if len(evidence) > 10000 {
		evidence = evidence[:10000]
	}

	dispute := &models.Dispute{
		BookingID:      bookingID,
		RaisedByUserID: userID,
		RaisedByRole:   userRole,
		Reason:         strings.TrimSpace(reason),
		EvidenceURLs:   evidence,
		Status:         DisputeStatusOpen,
	}

	if err := database.DB.Create(dispute).Error; err != nil {
		return nil, err
	}

	return dispute, nil
}

func truncateEvidence(evidence string) string {
	if len(evidence) <= 255 {
		return evidence
	}
	return evidence[:255]
}
