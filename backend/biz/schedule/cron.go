package schedule

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Spec is a 5-field cron expression (minute hour day month weekday) in the
// given location. Standard wildcards, lists, ranges and steps are supported.
type Spec struct {
	raw    string
	minute field
	hour   field
	dom    field
	month  field
	dow    field
}

type field struct {
	all  bool
	vals map[int]bool
}

// ParseCron parses a 5-field cron expression.
func ParseCron(expr string) (*Spec, error) {
	expr = strings.TrimSpace(expr)
	parts := strings.Fields(expr)
	if len(parts) != 5 {
		return nil, fmt.Errorf("cron must have 5 fields (minute hour day month weekday)")
	}
	s := &Spec{raw: expr}
	var err error
	if s.minute, err = parseField(parts[0], 0, 59); err != nil {
		return nil, fmt.Errorf("minute: %w", err)
	}
	if s.hour, err = parseField(parts[1], 0, 23); err != nil {
		return nil, fmt.Errorf("hour: %w", err)
	}
	if s.dom, err = parseField(parts[2], 1, 31); err != nil {
		return nil, fmt.Errorf("day: %w", err)
	}
	if s.month, err = parseField(parts[3], 1, 12); err != nil {
		return nil, fmt.Errorf("month: %w", err)
	}
	if s.dow, err = parseField(parts[4], 0, 6); err != nil {
		return nil, fmt.Errorf("weekday: %w", err)
	}
	return s, nil
}

func parseField(tok string, min, max int) (field, error) {
	tok = strings.TrimSpace(tok)
	if tok == "*" {
		return field{all: true}, nil
	}
	f := field{vals: map[int]bool{}}
	for _, part := range strings.Split(tok, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return f, fmt.Errorf("empty list item")
		}
		step := 1
		body := part
		if i := strings.Index(part, "/"); i >= 0 {
			body = part[:i]
			n, err := strconv.Atoi(part[i+1:])
			if err != nil || n <= 0 {
				return f, fmt.Errorf("invalid step in %q", part)
			}
			step = n
		}
		var lo, hi int
		if body == "*" {
			lo, hi = min, max
		} else if i := strings.Index(body, "-"); i >= 0 {
			var err error
			lo, err = strconv.Atoi(body[:i])
			if err != nil {
				return f, err
			}
			hi, err = strconv.Atoi(body[i+1:])
			if err != nil {
				return f, err
			}
		} else {
			n, err := strconv.Atoi(body)
			if err != nil {
				return f, fmt.Errorf("invalid value %q", body)
			}
			lo, hi = n, n
		}
		if lo < min || hi > max || lo > hi {
			return f, fmt.Errorf("value %d-%d out of range %d-%d", lo, hi, min, max)
		}
		for v := lo; v <= hi; v += step {
			f.vals[v] = true
		}
	}
	if len(f.vals) == 0 {
		return f, fmt.Errorf("field matches nothing")
	}
	return f, nil
}

func (f field) match(v int) bool {
	if f.all {
		return true
	}
	return f.vals[v]
}

// Next returns the next time at or after `from` (truncated to a minute,
// then advanced if `from` itself matches and exclusive is true) that satisfies
// the expression, evaluated in loc.
func (s *Spec) Next(from time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	t := from.In(loc).Truncate(time.Minute)
	// Always search from the next minute so "now" is not returned as next.
	t = t.Add(time.Minute)
	// Cap the search at ~4 years.
	limit := t.Add(4 * 366 * 24 * time.Hour)
	for t.Before(limit) {
		if s.month.match(int(t.Month())) && s.hour.match(t.Hour()) && s.minute.match(t.Minute()) && s.domDow(t) {
			return t
		}
		t = t.Add(time.Minute)
	}
	return time.Time{}
}

func (s *Spec) domDow(t time.Time) bool {
	domOK := s.dom.match(t.Day())
	dowOK := s.dow.match(int(t.Weekday())) // Sunday = 0
	if s.dom.all && s.dow.all {
		return true
	}
	if s.dom.all {
		return dowOK
	}
	if s.dow.all {
		return domOK
	}
	// If both are restricted, either may match (standard cron).
	return domOK || dowOK
}

func (s *Spec) String() string { return s.raw }
