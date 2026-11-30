package cloudnode

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var hostRuleRe = regexp.MustCompile(`(?i)^\s*(\d+(?:\.\d+)?)\s*([cg])\s*(\d+(?:\.\d+)?)\s*([cg])\s*$`)

func FormatHostRule(cpu int, memoryGiB float64) string {
	if cpu < 1 {
		cpu = 1
	}
	return fmt.Sprintf("%dC%sG", cpu, formatGiB(memoryGiB))
}

func formatGiB(v float64) string {
	if v <= 0 {
		return "0"
	}
	if math.Abs(v-math.Round(v)) < 0.05 {
		return strconv.Itoa(int(math.Round(v)))
	}
	return strings.TrimRight(strings.TrimRight(strconv.FormatFloat(math.Round(v*2)/2, 'f', 1, 64), "0"), ".")
}

func MemoryGiBFromMiB(mib int64) float64 {
	if mib <= 0 {
		return 0
	}
	return math.Round(float64(mib)/1024*2) / 2
}

func ParseHostRule(s string) (cpu int, memoryGiB float64, ok bool) {
	m := hostRuleRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, 0, false
	}
	a, err1 := strconv.ParseFloat(m[1], 64)
	b, err2 := strconv.ParseFloat(m[3], 64)
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	ua, ub := strings.ToLower(m[2]), strings.ToLower(m[4])
	if ua == ub {
		return 0, 0, false
	}
	var c, g float64
	if ua == "c" {
		c, g = a, b
	} else {
		c, g = b, a
	}
	if c < 1 || g <= 0 {
		return 0, 0, false
	}
	return int(math.Round(c)), g, true
}

func SameHostRule(rule string, cpu int, memoryGiB float64) bool {
	c, g, ok := ParseHostRule(rule)
	if !ok {
		return false
	}
	return c == cpu && math.Abs(g-memoryGiB) < 0.05
}

func PreferInstanceType(provider, family, typ string) int {
	f := strings.ToUpper(strings.TrimSpace(family))
	t := strings.ToLower(strings.TrimSpace(typ))
	if f == "" {
		if i := strings.IndexAny(t, "."); i > 0 {
			f = strings.ToUpper(t[:i])
		}
	}
	if provider == "aws" {
		switch {
		case strings.HasPrefix(t, "t3."):
			return 10
		case strings.HasPrefix(t, "t3a."):
			return 11
		case strings.HasPrefix(t, "t2."):
			return 20
		case strings.HasPrefix(t, "m7i."):
			return 30
		case strings.HasPrefix(t, "m6i."):
			return 31
		case strings.HasPrefix(t, "m6a."):
			return 32
		case strings.HasPrefix(t, "m5."):
			return 33
		case strings.HasPrefix(t, "c7i."):
			return 40
		case strings.HasPrefix(t, "c6i."):
			return 41
		case strings.HasPrefix(t, "c5."):
			return 42
		default:
			return 80
		}
	}
	switch f {
	case "S5":
		return 10
	case "SA2":
		return 11
	case "SA3":
		return 12
	case "S6", "SA5", "SA9":
		return 13
	case "S4", "SA4":
		return 20
	case "S3", "SN3":
		return 30
	case "M5", "MA3", "M6":
		return 40
	default:
		return 80
	}
}

func SuitableHost(cpu int, memoryGiB float64, gpu int64) bool {
	if gpu > 0 || cpu < 1 || cpu > 16 || memoryGiB < 0.5 || memoryGiB > 64 {
		return false
	}
	return true
}
