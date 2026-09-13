package services

import (
	"testing"
	"time"

	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
)

func TestResolveRecurringDayOfWeek(t *testing.T) {
	date := time.Date(2024, time.June, 12, 0, 0, 0, 0, time.UTC)
	selected := 2
	req := dto.CreateBookingRequest{
		Frequency:     "weekly",
		ScheduledDate: "2024-06-12",
		DayOfWeek:     &selected,
	}

	if got := resolveRecurringDayOfWeek(req, date); got != selected {
		t.Fatalf("resolveRecurringDayOfWeek() = %d, want %d", got, selected)
	}

	if got := resolveRecurringDayOfWeek(dto.CreateBookingRequest{Frequency: "weekly", ScheduledDate: "2024-06-12"}, date); got != int(date.Weekday()) {
		t.Fatalf("resolveRecurringDayOfWeek() fallback = %d, want %d", got, int(date.Weekday()))
	}
}

func TestParseCustomScheduleDates(t *testing.T) {
	req := dto.CreateBookingRequest{
		Frequency:     "custom",
		CustomDates:   []string{"2024-06-12", "2024-06-14", "bad-date"},
		ScheduledDate: "2024-06-12",
	}

	got, err := parseCustomScheduleDates(req)
	if err != nil {
		t.Fatalf("parseCustomScheduleDates() returned error: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("parseCustomScheduleDates() length = %d, want 2", len(got))
	}
	if got[0].Format("2006-01-02") != "2024-06-12" {
		t.Fatalf("first parsed date = %s, want 2024-06-12", got[0].Format("2006-01-02"))
	}
	if got[1].Format("2006-01-02") != "2024-06-14" {
		t.Fatalf("second parsed date = %s, want 2024-06-14", got[1].Format("2006-01-02"))
	}
}

func TestBookingCustomDatesRoundTrip(t *testing.T) {
	input := []string{"2024-06-14", "2024-06-12", "2024-06-12"}
	serialized := serializeBookingCustomDates(input)
	parsed, err := parseBookingCustomDates(serialized)
	if err != nil {
		t.Fatalf("parseBookingCustomDates() returned error: %v", err)
	}
	if len(parsed) != 2 {
		t.Fatalf("parsed custom dates length = %d, want 2", len(parsed))
	}
	if parsed[0] != "2024-06-12" {
		t.Fatalf("first date = %s, want 2024-06-12", parsed[0])
	}
	if parsed[1] != "2024-06-14" {
		t.Fatalf("second date = %s, want 2024-06-14", parsed[1])
	}
}

func TestBookingPrimaryScheduledDateUsesEarliestCustomDate(t *testing.T) {
	booking := models.Booking{
		Frequency:     "custom",
		ScheduledDate: time.Date(2024, time.June, 14, 0, 0, 0, 0, time.UTC),
		CustomDates:   serializeBookingCustomDates([]string{"2024-06-14", "2024-06-12", "2024-06-18"}),
	}

	if got := bookingPrimaryScheduledDate(&booking); got != "2024-06-12" {
		t.Fatalf("bookingPrimaryScheduledDate() = %s, want 2024-06-12", got)
	}
}
