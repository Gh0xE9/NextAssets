package schedule

import (
	"testing"
	"time"
)

func TestParseCronAndNext(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 12, 1, 0, 10, 30, 0, loc) // Tuesday

	spec, err := ParseCron("15 2 * * *")
	if err != nil {
		t.Fatal(err)
	}
	next := spec.Next(from, loc)
	want := time.Date(2026, 12, 1, 2, 15, 0, 0, loc)
	if !next.Equal(want) {
		t.Fatalf("daily 02:15: got %s want %s", next, want)
	}

	// After that minute, next day.
	next = spec.Next(want, loc)
	want2 := time.Date(2026, 12, 2, 2, 15, 0, 0, loc)
	if !next.Equal(want2) {
		t.Fatalf("next day: got %s want %s", next, want2)
	}

	weekly, err := ParseCron("0 9 * * 1") // Mondays 09:00
	if err != nil {
		t.Fatal(err)
	}
	wn := weekly.Next(from, loc)
	// from is Tuesday Dec 1 2026; next Monday is Dec 7.
	if !wn.Equal(time.Date(2026, 12, 7, 9, 0, 0, 0, loc)) {
		t.Fatalf("weekly Monday: got %s", wn)
	}

	step, err := ParseCron("*/15 * * * *")
	if err != nil {
		t.Fatal(err)
	}
	sn := step.Next(from, loc) // 00:10:30 -> 00:15
	if !sn.Equal(time.Date(2026, 12, 1, 0, 15, 0, 0, loc)) {
		t.Fatalf("step 15: got %s", sn)
	}

	if _, err := ParseCron("99 * * * *"); err == nil {
		t.Fatal("invalid minute must fail")
	}
	if _, err := ParseCron("* * *"); err == nil {
		t.Fatal("short expression must fail")
	}
}

func TestNextRunIntervalAndTZ(t *testing.T) {
	from := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	got, err := NextRun("interval", 90, "", "Asia/Shanghai", from)
	if err != nil {
		t.Fatal(err)
	}
	if got.Sub(from) != 90*time.Minute {
		t.Fatalf("interval: %s - %s = %s", got, from, got.Sub(from))
	}
	// Display zone is Shanghai (UTC+8) but the instant is +90m.
	if _, off := got.Zone(); off != 8*3600 {
		t.Fatalf("expected Shanghai offset, got %d", off)
	}

	cronNext, err := NextRun("cron", 0, "30 18 * * *", "Asia/Shanghai", from)
	if err != nil {
		t.Fatal(err)
	}
	loc, _ := time.LoadLocation("Asia/Shanghai")
	want := time.Date(2026, 12, 1, 18, 30, 0, 0, loc)
	if !cronNext.Equal(want) {
		t.Fatalf("cron next: got %s want %s", cronNext, want)
	}

	if _, err := NextRun("interval", 0, "", "", from); err == nil {
		t.Fatal("zero interval must fail")
	}
	if _, err := LoadTZ("Not/AZone"); err == nil {
		t.Fatal("unknown tz must fail")
	}
	loc2, err := LoadTZ("")
	if err != nil || loc2.String() != "Asia/Shanghai" {
		t.Fatalf("default tz: %v %v", loc2, err)
	}
}
