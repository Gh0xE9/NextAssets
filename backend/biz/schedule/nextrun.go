package schedule

import (
	"fmt"
	"strings"
	"time"
)

const (
	KindInterval = "interval"
	KindCron     = "cron"
)

// NextRun computes the next fire time after `from` for an interval (minutes)
// or a cron expression, in the named IANA timezone (default Asia/Shanghai).
func NextRun(kind string, intervalMin int, cronExpr, timezone string, from time.Time) (time.Time, error) {
	loc, err := LoadTZ(timezone)
	if err != nil {
		return time.Time{}, err
	}
	from = from.In(loc)
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "", KindInterval:
		if intervalMin < 1 {
			return time.Time{}, fmt.Errorf("interval must be at least 1 minute")
		}
		if intervalMin > 30*24*60 {
			return time.Time{}, fmt.Errorf("interval must be at most 30 days")
		}
		return from.Add(time.Duration(intervalMin) * time.Minute), nil
	case KindCron:
		spec, err := ParseCron(cronExpr)
		if err != nil {
			return time.Time{}, err
		}
		next := spec.Next(from, loc)
		if next.IsZero() {
			return time.Time{}, fmt.Errorf("cron expression does not fire in the next 4 years")
		}
		return next, nil
	default:
		return time.Time{}, fmt.Errorf("unknown schedule kind %q", kind)
	}
}

// LoadTZ loads an IANA zone, defaulting to Asia/Shanghai when empty.
func LoadTZ(name string) (*time.Location, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.EqualFold(name, "auto") {
		name = "Asia/Shanghai"
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("unknown timezone %q", name)
	}
	return loc, nil
}
