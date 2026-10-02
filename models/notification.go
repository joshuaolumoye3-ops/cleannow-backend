package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	EventBookingCancelled                     = "booking_cancelled"
	EventBookingScheduleChanged               = "booking_schedule_changed"
	EventUnassignedBookingReminder            = "unassigned_booking_reminder"
	EventBookingPaymentConfirmed              = "booking_payment_confirmed"
	EventJobSuggestionReceived                = "job_suggestion_received"
	EventJobSuggestionExpiringSoon            = "job_suggestion_expiring_soon"
	EventJobAcceptedConfirmed                 = "job_accepted_confirmed"
	EventBookingAdminEscalated                = "booking_admin_escalated"
	EventJobReassignedByAdmin                 = "job_reassigned_by_admin"
	EventCleanerOnTheWay                      = "cleaner_on_the_way"
	EventCleanerArrived                       = "cleaner_arrived"
	EventJobCompleted                         = "job_completed"
	EventJobTaskCompleted                     = "job_task_completed"
	EventJobAllTasksCompleted                 = "job_all_tasks_completed"
	EventNewChatMessage                       = "new_chat_message"
	EventCleanerApplicationApproved           = "cleaner_application_approved"
	EventCleanerApplicationRejected           = "cleaner_application_rejected"
	EventCleanerAccountSuspended              = "cleaner_account_suspended"
	EventCleanerAccountUnsuspended            = "cleaner_account_unsuspended"
	EventAdminMessage                         = "admin_message"
	EventAdminBroadcast                       = "admin_broadcast"
	EventBookingReassignedSearchingNewCleaner = "booking_reassigned_searching_new_cleaner"
	EventPayoutProcessed                      = "payout_processed"
	EventPayoutRequested                      = "payout_requested"
	EventRefundRejected                       = "refund_rejected"
	EventRefundDetailsRequested               = "refund_details_requested"
)

type Notification struct {
	ID        uuid.UUID  `gorm:"type:char(36);primaryKey" json:"id"`
	UserID    uuid.UUID  `gorm:"type:char(36);not null;index:idx_notification_user_read,priority:1;index:idx_notification_user_created,priority:1" json:"user_id"`
	EventType string     `gorm:"type:varchar(100);not null" json:"event_type"`
	Title     string     `gorm:"type:varchar(255);not null" json:"title"`
	Body      string     `gorm:"type:text;not null" json:"body"`
	Data      string     `gorm:"type:text" json:"data"`
	IsRead    bool       `gorm:"not null;default:false;index:idx_notification_user_read,priority:2" json:"is_read"`
	ReadAt    *time.Time `json:"read_at,omitempty"`
	CreatedAt time.Time  `gorm:"index:idx_notification_user_created,priority:2" json:"created_at"`
}

func (n *Notification) BeforeCreate(tx *gorm.DB) error {
	if n.ID == uuid.Nil {
		n.ID = uuid.New()
	}
	return nil
}
