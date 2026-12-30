package model

import (
	"testing"
	"time"
)

func TestMaintenanceWindowActiveRecurrence(t *testing.T) {
	start := time.Date(2026, 1, 1, 2, 0, 0, 0, time.UTC)
	end := start.Add(2 * time.Hour)

	if MaintenanceWindowActive(start, end, "", start.Add(time.Hour)) != true {
		t.Fatal("one-shot window should be active during the original interval")
	}
	if MaintenanceWindowActive(start, end, "", end) {
		t.Fatal("one-shot window should end at ends_at")
	}
	if MaintenanceWindowActive(start, end, "daily", start.Add(24*time.Hour+time.Hour)) != true {
		t.Fatal("daily window should repeat 24h later")
	}
	if MaintenanceWindowActive(start, end, "daily", start.Add(24*time.Hour+3*time.Hour)) {
		t.Fatal("daily window should be inactive after its duration")
	}
	if MaintenanceWindowActive(start, end, "weekly", start.Add(7*24*time.Hour+time.Hour)) != true {
		t.Fatal("weekly window should repeat 7d later")
	}
	if MaintenanceWindowActive(start, end, "weekly", start.Add(24*time.Hour+time.Hour)) {
		t.Fatal("weekly window should not fire on the next day")
	}
	if MaintenanceWindowActive(start, end, "daily", start.Add(-time.Minute)) {
		t.Fatal("window should be inactive before starts_at")
	}

	// Starts more than 292 years ago (exceeds time.Duration max ~292y).
	oldStart := time.Date(1600, 1, 1, 2, 0, 0, 0, time.UTC)
	oldEnd := oldStart.Add(2 * time.Hour)
	nowActive := time.Date(2026, 6, 15, 3, 0, 0, 0, time.UTC)
	nowInactive := time.Date(2026, 6, 15, 5, 0, 0, 0, time.UTC)
	if !MaintenanceWindowActive(oldStart, oldEnd, "daily", nowActive) {
		t.Fatal("ancient daily window should still be active during its daily interval")
	}
	if MaintenanceWindowActive(oldStart, oldEnd, "daily", nowInactive) {
		t.Fatal("ancient daily window should be inactive outside its daily interval")
	}
	// Exact weekly alignment: add an exact multiple of 7 days (>300y).
	weeksLater := oldStart.AddDate(0, 0, 7*16000)
	if !MaintenanceWindowActive(oldStart, oldEnd, "weekly", weeksLater.Add(time.Hour)) {
		t.Fatal("ancient weekly window should be active on matching weekday")
	}
	if MaintenanceWindowActive(oldStart, oldEnd, "weekly", weeksLater.Add(24*time.Hour+time.Hour)) {
		t.Fatal("ancient weekly window should be inactive on non-matching weekday")
	}
}
