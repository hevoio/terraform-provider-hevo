package resources

import (
	"testing"
	"time"
)

func TestCronTooFrequent(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 30, 10, 17, 0, 0, time.UTC)

	tests := []struct {
		expression string
		expected   bool
	}{
		{"*/2 * * * *", true},
		{"* * * * *", true},
		{"0,2 * * * *", true},
		{"0,58 * * * *", true},
		{"0,58 0,23 * * *", true},
		{"0,58 0,23 1,31 * *", true},
		{"*/5 * * * *", false},
		{"0 * * * *", false},
		{"30 2 * * 1-5", false},
		{"0,30 9-17 * * MON-FRI", false},
		{"@hourly", false},
		{"not a cron", false},
	}
	for _, tt := range tests {
		t.Run(tt.expression, func(t *testing.T) {
			t.Parallel()

			if got := cronTooFrequent(tt.expression, now); got != tt.expected {
				t.Errorf("cronTooFrequent(%q) = %t, want %t", tt.expression, got, tt.expected)
			}
		})
	}
}

func TestIsFiveFieldCron(t *testing.T) {
	t.Parallel()

	tests := []struct {
		expression string
		expected   bool
	}{
		{"*/5 * * * *", true},
		{"0 9 * * 7", true},
		{"0 9 * * 1-7", true},
		{"0 9 * * MON-FRI", true},
		{" 0  9 * * *", true},
		{"0,30 9-17/2 * JAN *", true},
		{"hello", false},
		{"@hourly", false},
		{"", false},
		{"0 9 * *", false},
		{"0 0 1 1 * 2027", false},
		{"0 9 ? * *", false},
		{"0 9 * * 1#2", false},
	}
	for _, tt := range tests {
		t.Run(tt.expression, func(t *testing.T) {
			t.Parallel()

			if got := isFiveFieldCron(tt.expression); got != tt.expected {
				t.Errorf("isFiveFieldCron(%q) = %t, want %t", tt.expression, got, tt.expected)
			}
		})
	}
}
