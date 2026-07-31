package services

import (
	"reflect"
	"testing"
)

func TestNormalizeAvailableJobsQuery(t *testing.T) {
	q := AvailableJobsQuery{Page: 0, Limit: 500, MaxDistanceKm: -1}
	q.normalize()

	if q.Page != 1 {
		t.Fatalf("normalized page = %d, want 1", q.Page)
	}
	if q.Limit != 100 {
		t.Fatalf("normalized limit = %d, want 100", q.Limit)
	}
	if q.MaxDistanceKm != 0 {
		t.Fatalf("normalized max distance = %v, want 0", q.MaxDistanceKm)
	}
}

func TestBuildFilterTerms(t *testing.T) {
	got := buildFilterTerms("Apartment Cleaning, office-cleaning , , express-cleaning")
	want := []string{"apartment cleaning", "office-cleaning", "express-cleaning"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("buildFilterTerms() = %v, want %v", got, want)
	}
}

func TestCleanerAvailabilityAccess(t *testing.T) {
	t.Run("approved cleaners can access jobs", func(t *testing.T) {
		allowed, msg := cleanerAvailabilityAccess("approved", true)
		if !allowed {
			t.Fatal("expected approved cleaner to be allowed")
		}
		if msg != "" {
			t.Fatalf("expected empty message for approved cleaner, got %q", msg)
		}
	})

	t.Run("pending cleaners get a clear review message", func(t *testing.T) {
		allowed, msg := cleanerAvailabilityAccess("pending_review", false)
		if allowed {
			t.Fatal("expected pending cleaner to be blocked")
		}
		if msg == "" || !reflect.DeepEqual([]byte(msg), []byte(msg)) {
			t.Fatalf("expected a review message, got %q", msg)
		}
		if !contains(msg, "admin review") {
			t.Fatalf("expected review guidance in message, got %q", msg)
		}
	})
}

func TestBuildChecklistItemsFromBookingData(t *testing.T) {
	items := buildChecklistItems("Office cleaning", []map[string]interface{}{
		{"name": "Oven cleaning"},
		{"title": "Window polish"},
	})

	if len(items) != 3 {
		t.Fatalf("expected 3 checklist items, got %d", len(items))
	}
	if items[0].Label != "Office cleaning" {
		t.Fatalf("expected main service label, got %q", items[0].Label)
	}
	if items[1].Label != "Oven cleaning" {
		t.Fatalf("expected first extra label, got %q", items[1].Label)
	}
	if items[2].Label != "Window polish" {
		t.Fatalf("expected second extra label, got %q", items[2].Label)
	}
}

func TestCanCompleteJobFromStatus(t *testing.T) {
	tests := []struct {
		name   string
		status string
		want   bool
	}{
		{name: "in progress", status: "IN_PROGRESS", want: true},
		{name: "arrived", status: "ARRIVED", want: true},
		{name: "on the way", status: "ON_THE_WAY", want: true},
		{name: "confirmed", status: "CONFIRMED", want: false},
		{name: "completed", status: "COMPLETED", want: false},
		{name: "reviewed", status: "REVIEWED", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := canCompleteJobFromStatus(tt.status); got != tt.want {
				t.Fatalf("canCompleteJobFromStatus(%q) = %v, want %v", tt.status, got, tt.want)
			}
		})
	}
}

func contains(s, substr string) bool {
	return len(substr) == 0 || (len(s) >= len(substr) && (s == substr || containsAt(s, substr)))
}

func containsAt(s, substr string) bool {
	for i := 0; i+len(substr) <= len(s); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
