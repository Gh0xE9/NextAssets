package node

import (
	"encoding/json"
	"strings"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"github.com/Gh0xE9/NextAssets/backend/biz/scanengine"
)

// mergeIncomingAsset copies durable fields from an existing row onto the
// incoming scan result and unions JSON context so a later engine (or rescan)
// cannot wipe keys written by an earlier one, such as secret / urlinfo / jsinfo.
func mergeIncomingAsset(existing, incoming *model.Asset) {
	if existing == nil || incoming == nil {
		return
	}
	incoming.ID = existing.ID
	incoming.CreateTime = existing.CreateTime
	incoming.Note = existing.Note
	incoming.Tags = mergeTags(existing.Tags, incoming.Tags)
	incoming.Context = mergeAssetContext(existing.Context, incoming.Context)
	if incoming.Domain == "" {
		incoming.Domain = existing.Domain
	}
	if incoming.IP == "" {
		incoming.IP = existing.IP
	}
	if incoming.Country == "" {
		incoming.Country = existing.Country
	}
	if incoming.CountryIcon == "" {
		incoming.CountryIcon = existing.CountryIcon
	}
	if incoming.Province == "" {
		incoming.Province = existing.Province
	}
	if incoming.CountryEn == "" {
		incoming.CountryEn = existing.CountryEn
	}
	if incoming.CountryCode == "" {
		incoming.CountryCode = existing.CountryCode
	}
	if incoming.Status == 0 {
		incoming.Status = existing.Status
	}
}

func mergeAssetContext(oldS, newS string) string {
	if strings.TrimSpace(newS) == "" {
		return oldS
	}
	if strings.TrimSpace(oldS) == "" {
		return newS
	}
	oldM := parseJSONMap(oldS)
	newM := parseJSONMap(newS)
	if oldM == nil {
		return newS
	}
	if newM == nil {
		return oldS
	}
	out := make(map[string]json.RawMessage, len(oldM)+len(newM))
	for k, v := range oldM {
		out[k] = v
	}
	oldEngine := ""
	if ov, ok := oldM["engine"]; ok {
		oldEngine = strings.ToLower(jsonString(ov))
	}
	newEngine := ""
	if nv, ok := newM["engine"]; ok {
		newEngine = strings.ToLower(jsonString(nv))
	}
	// A thinner fscan payload must not clobber richer NextAssets web/content
	// fields, whereas a fresh NextAssets / same-engine rescan updates mutable
	// fields (title, cert, status_code, server, screenshot, etc.) so title
	// changes and renewed TLS certificates are reflected accurately.
	thinnerFscan := newEngine == "fscan" && strings.Contains(oldEngine, "nextassets")

	for k, nv := range newM {
		ov, ok := out[k]
		if !ok || isEmptyJSON(ov) {
			if !isEmptyJSON(nv) {
				out[k] = nv
			}
			continue
		}
		if isEmptyJSON(nv) {
			continue
		}
		if k == "engine" {
			out[k] = mergeEngineJSON(ov, nv)
			continue
		}
		if merged, ok := mergeJSONArrays(ov, nv); ok {
			out[k] = merged
			continue
		}
		if !thinnerFscan {
			out[k] = nv
		}
	}
	b, err := json.Marshal(out)
	if err != nil {
		return oldS
	}
	return string(b)
}

func parseJSONMap(s string) map[string]json.RawMessage {
	var m map[string]json.RawMessage
	if json.Unmarshal([]byte(s), &m) != nil {
		return nil
	}
	return m
}

func isEmptyJSON(raw json.RawMessage) bool {
	s := strings.TrimSpace(string(raw))
	return s == "" || s == "null" || s == `""` || s == "[]" || s == "{}"
}

func mergeEngineJSON(oldV, newV json.RawMessage) json.RawMessage {
	joined, list, err := scanengine.Normalize(jsonString(oldV)+","+jsonString(newV), nil)
	if err != nil || len(list) == 0 {
		if b, err := json.Marshal(jsonString(oldV)); err == nil {
			return b
		}
		return oldV
	}
	b, err := json.Marshal(joined)
	if err != nil {
		return oldV
	}
	return b
}

func jsonString(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return strings.Trim(strings.TrimSpace(string(raw)), `"`)
}

func mergeJSONArrays(oldV, newV json.RawMessage) (json.RawMessage, bool) {
	var oldA, newA []json.RawMessage
	if json.Unmarshal(oldV, &oldA) != nil || json.Unmarshal(newV, &newA) != nil {
		return nil, false
	}
	seen := make(map[string]bool, len(oldA)+len(newA))
	out := make([]json.RawMessage, 0, len(oldA)+len(newA))
	for _, item := range append(oldA, newA...) {
		key := strings.TrimSpace(string(item))
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, item)
	}
	b, err := json.Marshal(out)
	if err != nil {
		return oldV, true
	}
	return b, true
}
