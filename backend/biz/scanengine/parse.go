package scanengine

import (
	"fmt"
	"strings"
)

const (
	NextAssets = "nextassets"
	Fscan      = "fscan"
	Nuclei     = "nuclei"
)

// Parse accepts the legacy `engine` string (a single name or a comma-separated
// list) and/or an `engines` slice. When engines is non-empty it is the source
// of truth; otherwise engine is split. Unknown names return an error. An empty
// input returns a nil list (call Normalize to apply the default).
func Parse(engine string, engines []string) ([]string, error) {
	var raw []string
	if len(engines) > 0 {
		raw = engines
	} else {
		raw = splitEngine(engine)
	}
	out := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, item := range raw {
		name := normalizeName(item)
		if name == "" {
			continue
		}
		if name != NextAssets && name != Fscan && name != Nuclei {
			return nil, fmt.Errorf("unknown scan engine: %s", item)
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// Normalize is Parse plus the product default of nextassets when nothing was selected.
func Normalize(engine string, engines []string) (string, []string, error) {
	list, err := Parse(engine, engines)
	if err != nil {
		return "", nil, err
	}
	if len(list) == 0 {
		list = []string{NextAssets}
	}
	return Join(list), list, nil
}

func Join(engines []string) string {
	return strings.Join(engines, ",")
}

func Has(engines []string, name string) bool {
	name = normalizeName(name)
	for _, e := range engines {
		if e == name {
			return true
		}
	}
	return false
}

func splitEngine(engine string) []string {
	engine = strings.TrimSpace(engine)
	if engine == "" {
		return nil
	}
	engine = strings.ReplaceAll(engine, "+", ",")
	engine = strings.ReplaceAll(engine, "|", ",")
	engine = strings.ReplaceAll(engine, ";", ",")
	engine = strings.ReplaceAll(engine, " ", ",")
	return strings.Split(engine, ",")
}

func normalizeName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.Trim(s, "-_")
	return s
}
