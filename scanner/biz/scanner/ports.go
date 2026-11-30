package scanner

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// MaxPortsPerHost caps how many ports a single host can be asked to scan, so
// a typo such as "1-655350" cannot turn into an unbounded job.
const MaxPortsPerHost = 65535

// ParsePorts parses "80,443,8000-8100" into a sorted, de-duplicated list.
func ParsePorts(spec string) ([]int, error) {
	seen := map[int]bool{}
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if lo, hi, ok := strings.Cut(part, "-"); ok {
			a, err1 := strconv.Atoi(strings.TrimSpace(lo))
			b, err2 := strconv.Atoi(strings.TrimSpace(hi))
			if err1 != nil || err2 != nil || a < 1 || b > 65535 || a > b {
				return nil, fmt.Errorf("无效端口范围: %s", part)
			}
			for p := a; p <= b; p++ {
				seen[p] = true
			}
			continue
		}
		p, err := strconv.Atoi(part)
		if err != nil || p < 1 || p > 65535 {
			return nil, fmt.Errorf("无效端口: %s", part)
		}
		seen[p] = true
	}
	if len(seen) == 0 {
		return nil, fmt.Errorf("端口列表为空")
	}
	if len(seen) > MaxPortsPerHost {
		return nil, fmt.Errorf("端口数量超过上限 %d", MaxPortsPerHost)
	}
	out := make([]int, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Ints(out)
	return out, nil
}
