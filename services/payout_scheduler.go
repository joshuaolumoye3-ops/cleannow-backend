package services

import (
	"log"
	"strings"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
)

// defaultPayoutSchedulerInterval is how often the cron sweeps for eligible
// pending payouts. Payout timing itself is governed by payout_delay_hours /
// payout_schedule (checked on every sweep) — this interval only controls
// how promptly a payout that just became eligible gets picked up.
const defaultPayoutSchedulerInterval = 5 * time.Minute

// StartPayoutScheduler launches the background payout cron as a goroutine
// and returns immediately. Call once from main() after database.Connect().
//
// Every tick it re-reads platform settings fresh (so an admin toggling
// auto_payout_enabled or changing payout_schedule takes effect on the very
// next sweep, no restart needed) and, if auto-payout is on and the current
// moment falls inside the configured schedule window, releases every
// pending payout that has cleared its delay window and meets the minimum
// threshold — via the exact same ReleaseAdminPayout path (locked row,
// status re-checked, real Stripe transfer) an admin's manual release uses.
func StartPayoutScheduler(interval time.Duration) {
	if interval <= 0 {
		interval = defaultPayoutSchedulerInterval
	}
	go func() {
		for {
			runPayoutSchedulerTick()
			time.Sleep(interval)
		}
	}()
	log.Printf("[payout_scheduler] started, interval=%s", interval)
}

// runPayoutSchedulerTick is the actual sweep logic, split out so it can also
// be invoked directly (e.g. from an admin "run payouts now" endpoint or a
// test) without waiting for the next tick.
func runPayoutSchedulerTick() {
	settings, err := GetPlatformSettings()
	if err != nil {
		log.Printf("[payout_scheduler] failed to load platform settings: %v", err)
		return
	}

	if !settings.AutoPayoutEnabled {
		// Admin wants every payout manually approved — leave everything
		// "pending" for ReleaseAdminPayout / the admin dashboard. Do
		// nothing here at all.
		return
	}

	if !isPayoutScheduleWindowOpen(settings.PayoutSchedule, time.Now().In(businessLocationFor(settings))) {
		return
	}

	minAmount := parseSettingsAmount(settings.MinPayoutThresholdAmount)

	query := database.DB.Model(&models.Payout{}).Where("status = ?", "pending")
	if settings.PayoutDelayHours > 0 {
		cutoff := time.Now().Add(-time.Duration(settings.PayoutDelayHours) * time.Hour)
		query = query.Where("created_at <= ?", cutoff)
	}
	// payout_delay_hours == 0 means "no delay" — every pending payout is
	// immediately eligible on this dimension (cleaner-requested withdrawals
	// with delay=0 are already released synchronously at request time in
	// RequestCleanerPayout, so this mainly catches system-aggregated
	// payouts, which have no "request" moment to hook into).
	if minAmount > 0 {
		query = query.Where("net_amount >= ?", minAmount)
	}

	var payoutIDs []uuid.UUID
	if err := query.Order("created_at asc").Limit(200).Pluck("id", &payoutIDs).Error; err != nil {
		log.Printf("[payout_scheduler] failed to query eligible payouts: %v", err)
		return
	}

	for _, id := range payoutIDs {
		if err := ReleaseAdminPayout(id.String(), "auto-released by payout scheduler", "system"); err != nil {
			// One payout failing (e.g. a Stripe decline, a missing bank
			// snapshot) must never block the rest of the batch — log and
			// move on; it stays "pending" and will be retried next tick.
			log.Printf("[payout_scheduler] failed to release payout %s: %v", id, err)
			continue
		}
		log.Printf("[payout_scheduler] released payout %s", id)
	}
}

// isPayoutScheduleWindowOpen interprets the admin-configured payout_schedule
// string. Two shapes are supported:
//   - Anything containing "all" (case-insensitive) — e.g. "all_time",
//     "All time", "anytime" — payouts can go out any day, any time.
//   - Anything else (including the seeded default "Weekly (every Monday)")
//     is treated as the weekly schedule, which — per product decision —
//     runs on Fridays and Saturdays (the weekend payout window), not
//     literally "every Monday"; the label is kept flexible/free-text in
//     settings for display purposes, but the actual eligible days are
//     fixed to Friday/Saturday for the "weekly" mode.
func isPayoutScheduleWindowOpen(schedule string, now time.Time) bool {
	normalized := strings.ToLower(strings.TrimSpace(schedule))
	if strings.Contains(normalized, "all") {
		return true
	}
	weekday := now.Weekday()
	return weekday == time.Friday || weekday == time.Saturday
}
