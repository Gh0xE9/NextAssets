package agent

import (
	"fmt"
	"strings"
)

const (
	engineNextAssets = "nextassets"
	engineFscan      = "fscan"
	engineNuclei     = "nuclei"
)

func parseTaskEngines(engine string, engines []string) ([]string, error) {
	var raw []string
	if len(engines) > 0 {
		raw = engines
	} else {
		raw = splitEngine(engine)
	}
	out := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, item := range raw {
		name := strings.ToLower(strings.TrimSpace(item))
		name = strings.Trim(name, "-_")
		if name == "" {
			continue
		}
		if name != engineNextAssets && name != engineFscan && name != engineNuclei {
			return nil, fmt.Errorf("unknown engine: %s", item)
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out, nil
}

func splitEngine(engine string) []string {
	engine = strings.TrimSpace(engine)
	if engine == "" {
		return nil
	}
	for _, sep := range []string{"+", "|", ";", " "} {
		engine = strings.ReplaceAll(engine, sep, ",")
	}
	return strings.Split(engine, ",")
}

func hasEngine(engines []string, name string) bool {
	for _, e := range engines {
		if e == name {
			return true
		}
	}
	return false
}

// selectEngines decides which engines to run. Legacy tasks that stored
// engine=nextassets (or empty) but included fscan_opts still run fscan only.
// Combined values such as "nextassets,fscan", or an explicit engines slice,
// run every listed engine and never skip NextAssets just because fscan_opts is set.
func selectEngines(t *Task) (wantNA, wantFscan, wantNuclei bool, err error) {
	if t == nil {
		return false, false, false, fmt.Errorf("unknown engine: <nil>")
	}
	list, err := parseTaskEngines(t.Engine, t.Engines)
	if err != nil {
		return false, false, false, err
	}
	if len(list) == 0 {
		list = []string{engineNextAssets}
	}
	wantNA = hasEngine(list, engineNextAssets)
	wantFscan = hasEngine(list, engineFscan)
	wantNuclei = hasEngine(list, engineNuclei)
	legacySingle := len(t.Engines) == 0 && (t.Engine == "" || t.Engine == engineNextAssets)
	if !wantFscan && !wantNuclei && len(t.FscanOpts) > 0 && legacySingle {
		return false, true, false, nil
	}
	return wantNA, wantFscan, wantNuclei, nil
}

type engineRunConfig struct {
	emitDone       bool
	emitCheckpoint bool
	progressBase   int
	progressSpan   int
}

func defaultEngineRunConfig() engineRunConfig {
	return engineRunConfig{emitDone: true, emitCheckpoint: true, progressBase: 0, progressSpan: 100}
}
