package service

import (
	"testing"
	"time"
)

func TestDashboardWeekStartMonday(t *testing.T) {
	loc := dashboardLocation()
	// Wednesday 2026-12-02 01:00 UTC+8 should start the week on Monday 2026-11-30.
	now := time.Date(2026, 12, 2, 1, 0, 0, 0, loc)
	today := dashboardDayStart(now)
	week := dashboardWeekStart(today)
	if today.Format("2006-01-02") != "2026-12-02" {
		t.Fatalf("today = %s", today)
	}
	if week.Format("2006-01-02") != "2026-11-30" {
		t.Fatalf("week start = %s, want 2026-11-30", week)
	}
	// Sunday should belong to the week that started the previous Monday.
	sun := dashboardDayStart(time.Date(2026, 12, 6, 23, 0, 0, 0, loc))
	if dashboardWeekStart(sun).Format("2006-01-02") != "2026-11-30" {
		t.Fatalf("sunday week start = %s", dashboardWeekStart(sun))
	}
}

func TestDashboardMonthStart(t *testing.T) {
	now := time.Date(2026, 11, 30, 2, 0, 0, 0, time.UTC) // 10:00 in UTC+8
	today := dashboardDayStart(now)
	if today.Format("2006-01-02 15:04") != "2026-11-30 00:00" {
		t.Fatalf("today = %s", today)
	}
	month := dashboardMonthStart(today)
	if month.Format("2006-01-02") != "2026-11-01" {
		t.Fatalf("month start = %s", month)
	}
}
