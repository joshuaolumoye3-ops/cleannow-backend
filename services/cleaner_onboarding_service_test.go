package services

import "testing"

func TestCleanerProfileStatusAllowsSubmission(t *testing.T) {
	tests := []struct {
		name   string
		status string
		want   bool
	}{
		{name: "empty status is editable", status: "", want: true},
		{name: "draft status is editable", status: "draft", want: true},
		{name: "legacy pending review falls back to draft flow", status: "pending_review", want: true},
		{name: "documents incomplete remains editable", status: "documents_incomplete", want: true},
		{name: "under review is not editable", status: "under_review", want: false},
		{name: "approved is not editable", status: "approved", want: false},
		{name: "rejected is not editable", status: "rejected", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cleanerProfileStatusAllowsSubmission(tt.status); got != tt.want {
				t.Fatalf("cleanerProfileStatusAllowsSubmission(%q) = %v, want %v", tt.status, got, tt.want)
			}
		})
	}
}
