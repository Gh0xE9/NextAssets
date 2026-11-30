package service

import "time"

// dashboardLocation is the timezone used for "today / this week / this month"
// dashboard buckets. The UI labels this as Beijing time (UTC+8).
func dashboardLocation() *time.Location {
	return time.FixedZone("CST", 8*3600)
}

func dashboardDayStart(now time.Time) time.Time {
	n := now.In(dashboardLocation())
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, n.Location())
}

func dashboardWeekStart(today time.Time) time.Time {
	offset := int(today.Weekday() - time.Monday)
	if offset < 0 {
		offset += 7
	}
	return today.AddDate(0, 0, -offset)
}

func dashboardMonthStart(today time.Time) time.Time {
	return time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
}
