package vulnlink

import (
	"strconv"
	"strings"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// LinkVuln associates a vulnerability with assets that match its text
// (and, when taskID is set, with assets already collected by that task).
func LinkVuln(db *gorm.DB, vuln model.Vuln, taskID uint) (int, error) {
	if db == nil || vuln.ID <= 0 {
		return 0, nil
	}
	targets := ExtractTargets(vuln.Name, vuln.Description, vuln.Request, vuln.Response)
	ids, err := MatchAssets(db, targets, taskID)
	if err != nil {
		return 0, err
	}
	return Attach(db, vuln.ID, ids)
}

// Attach writes vuln_assets rows, ignoring duplicates.
func Attach(db *gorm.DB, vulnID int64, assetIDs []int64) (int, error) {
	if vulnID <= 0 || len(assetIDs) == 0 {
		return 0, nil
	}
	rows := make([]model.VulnAssets, 0, len(assetIDs))
	seen := map[int64]bool{}
	for _, id := range assetIDs {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		rows = append(rows, model.VulnAssets{VulnID: vulnID, AssetsID: id})
	}
	if len(rows) == 0 {
		return 0, nil
	}
	if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error; err != nil {
		// Unique index may not exist on older databases; fall back to per-row insert.
		n := 0
		for _, r := range rows {
			var c int64
			db.Model(&model.VulnAssets{}).Where("vuln_id = ? AND assets_id = ?", r.VulnID, r.AssetsID).Count(&c)
			if c > 0 {
				continue
			}
			if err := db.Create(&r).Error; err != nil {
				return n, err
			}
			n++
		}
		return n, nil
	}
	return len(rows), nil
}

// MatchAssets finds asset IDs for extracted targets. When taskID is set,
// matches are preferred (and limited) to assets already linked to that task
// if any of them match; otherwise the search is global.
func MatchAssets(db *gorm.DB, targets []Target, taskID uint) ([]int64, error) {
	if db == nil || len(targets) == 0 {
		return nil, nil
	}
	var ips, hosts []string
	portsByHost := map[string][]int{}
	for _, t := range targets {
		if t.IP != "" {
			ips = append(ips, t.IP)
			if t.Port > 0 {
				portsByHost[t.IP] = append(portsByHost[t.IP], t.Port)
			}
		}
		if t.Host != "" && t.Host != t.IP {
			hosts = append(hosts, t.Host)
			if t.Port > 0 {
				portsByHost[t.Host] = append(portsByHost[t.Host], t.Port)
			}
		}
	}
	q := db.Model(&model.Asset{}).Select("assets.id", "assets.ip", "assets.domain", "assets.hash", "assets.context")
	if taskID > 0 {
		q = q.Joins("JOIN asset_tasks ON asset_tasks.asset_id = assets.id").Where("asset_tasks.task_id = ?", taskID)
	}
	ors := db.Session(&gorm.Session{NewDB: true})
	built := false
	if len(ips) > 0 {
		ors = ors.Or("ip IN ?", unique(ips))
		built = true
	}
	if len(hosts) > 0 {
		ors = ors.Or("LOWER(domain) IN ?", uniqueLower(hosts))
		built = true
	}
	var hashes []string
	for host, ports := range portsByHost {
		for _, p := range uniqueInts(ports) {
			hashes = append(hashes, hashOf(host, p))
		}
	}
	if len(hashes) > 0 {
		ors = ors.Or("hash IN ?", unique(hashes))
		built = true
	}
	if !built {
		return nil, nil
	}
	var assets []model.Asset
	if err := q.Where(ors).Find(&assets).Error; err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(assets))
	for i := range assets {
		if assetMatches(assets[i], targets) {
			ids = append(ids, assets[i].ID)
		}
	}
	return uniqueInt64(ids), nil
}

func assetMatches(a model.Asset, targets []Target) bool {
	ip := strings.TrimSpace(a.IP)
	dom := strings.ToLower(strings.TrimSpace(a.Domain))
	ctxPort := portFromContext(a.Context)
	hash := a.Hash
	for _, t := range targets {
		host := strings.ToLower(t.Host)
		// A port-less target must not attach to every port on the host.
		if t.Port == 0 && t.URL == "" {
			continue
		}
		if t.Port > 0 && ctxPort > 0 && t.Port != ctxPort && hash != hashOf(ip, t.Port) && hash != hashOf(host, t.Port) {
			continue
		}
		if t.IP != "" && ip != "" && t.IP == ip {
			if t.Port == 0 || ctxPort == 0 {
				if t.Port > 0 && (hash == hashOf(ip, t.Port) || hash == hashOf(host, t.Port)) {
					return true
				}
				if t.Port == 0 {
					continue
				}
				// Asset has no port in context: only match via hash.
				continue
			}
			if t.Port == ctxPort || hash == hashOf(ip, t.Port) {
				return true
			}
		}
		if host != "" && dom != "" && host == dom {
			if t.Port > 0 && (ctxPort == t.Port || ctxPort == 0 && hash == hashOf(host, t.Port)) {
				return true
			}
		}
		if t.Port > 0 && (hash == hashOf(t.IP, t.Port) || hash == hashOf(host, t.Port)) {
			return true
		}
	}
	return false
}

func portFromContext(ctx string) int {
	if ctx == "" {
		return 0
	}
	// Cheap extract: "port": 443 or "port":"443"
	for _, key := range []string{`"port":`, `"Port":`} {
		i := strings.Index(ctx, key)
		if i < 0 {
			continue
		}
		s := strings.TrimLeft(ctx[i+len(key):], " \"")
		n := 0
		for _, c := range s {
			if c < '0' || c > '9' {
				break
			}
			n = n*10 + int(c-'0')
			if n > 65535 {
				return 0
			}
		}
		if n > 0 {
			return n
		}
	}
	return 0
}

func hashOf(host string, port int) string {
	// Scanner uses md5 of "host:port" via utils.GenerateHash. We also try the
	// raw "host:port" equality against assets.hash in MatchAssets via this
	// helper for exact stored hashes, and additionally compare ip+port in
	// assetMatches. Callers pass both the md5 form (if we can import it)
	// and the composed key. See hash.go.
	return AssetHash(host, port)
}

func unique(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func uniqueLower(in []string) []string {
	for i := range in {
		in[i] = strings.ToLower(in[i])
	}
	return unique(in)
}

func uniqueInts(in []int) []int {
	seen := map[int]bool{}
	var out []int
	for _, n := range in {
		if n <= 0 || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out
}

func uniqueInt64(in []int64) []int64 {
	seen := map[int64]bool{}
	var out []int64
	for _, n := range in {
		if n <= 0 || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out
}

func AssetKey(host string, port int) string {
	return strings.ToLower(strings.TrimSpace(host)) + ":" + strconv.Itoa(port)
}

// PortFromContext is the exported form of portFromContext for list APIs.
func PortFromContext(ctx string) int { return portFromContext(ctx) }
