package watch

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	KindCert = "cert"
	KindPort = "port"
)

// Finding is a current (or recently resolved) watch observation.
type Finding struct {
	ID            uint       `json:"id" gorm:"primaryKey"`
	Kind          string     `json:"kind" gorm:"size:16;uniqueIndex:idx_watch_key,priority:1"`
	AssetID       int64      `json:"asset_id" gorm:"uniqueIndex:idx_watch_key,priority:2"`
	Port          int        `json:"port" gorm:"uniqueIndex:idx_watch_key,priority:3"`
	Fingerprint   string     `json:"fingerprint" gorm:"size:255"` // subject or service
	WindowDays    int        `json:"window_days"`                 // cert: 30/14/7/0, port: 0
	DaysLeft      int        `json:"days_left"`
	Severity      string     `json:"severity" gorm:"size:16"`
	Detail        string     `json:"detail" gorm:"size:500"`
	LastAlertedAt *time.Time `json:"last_alerted_at"`
	AlertedWindow int        `json:"alerted_window"`
	Open          bool       `json:"open" gorm:"index"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	// Joined at read time:
	IP     string `json:"ip" gorm:"-"`
	Domain string `json:"domain" gorm:"-"`
}

func (Finding) TableName() string { return "watch_findings" }

// Config is loaded from system settings.
type Config struct {
	Enabled         bool
	IntervalMin     int
	Windows         []int
	CriticalPorts   []int
	CooldownHours   int
}

func LoadConfig(db *gorm.DB) Config {
	c := Config{
		Enabled:       node.GetSetting(db, "watch.enabled") != "false",
		IntervalMin:   60,
		Windows:       ParseWindows(DefaultWindows),
		CriticalPorts: ParsePortList(DefaultCriticalPorts),
		CooldownHours: 24,
	}
	if v := node.GetSetting(db, "watch.interval_min"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 15 && n <= 24*60 {
			c.IntervalMin = n
		}
	}
	if v := node.GetSetting(db, "watch.cert_windows"); v != "" {
		if w := ParseWindows(v); len(w) > 0 {
			c.Windows = w
		}
	}
	if v := node.GetSetting(db, "watch.critical_ports"); v != "" {
		if p := ParsePortList(v); len(p) > 0 {
			c.CriticalPorts = p
		}
	}
	if v := node.GetSetting(db, "watch.alert_cooldown_hours"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= 30*24 {
			c.CooldownHours = n
		}
	}
	return c
}

func Ensure(db *gorm.DB) error {
	return db.AutoMigrate(&Finding{})
}

// EvalResult is a scan of the inventory plus newly alertable findings.
type EvalResult struct {
	Checked   int        `json:"checked"`
	Certs     int        `json:"certs"`
	Ports     int        `json:"critical_ports"`
	Open      int        `json:"open"`
	NewAlerts []Finding  `json:"new_alerts"`
}

// Evaluate walks known assets and upserts findings. It returns findings
// that should be notified (new, tightened window, or cooldown elapsed).
func Evaluate(db *gorm.DB, now time.Time) (EvalResult, error) {
	var res EvalResult
	if db == nil {
		return res, nil
	}
	cfg := LoadConfig(db)
	if now.IsZero() {
		now = time.Now().UTC()
	}
	var assets []model.Asset
	if err := db.Select("id", "ip", "domain", "context").Find(&assets).Error; err != nil {
		return res, err
	}
	portSet := map[int]bool{}
	for _, p := range cfg.CriticalPorts {
		portSet[p] = true
	}
	seen := map[string]bool{}
	var alerts []Finding
	for i := range assets {
		res.Checked++
		view := ParseAssetContext(assets[i].Context, now)
		view.ID = assets[i].ID
		view.IP = assets[i].IP
		view.Domain = assets[i].Domain
		if view.Cert.Present && view.Cert.NotAfter.After(time.Time{}) {
			win := WindowFor(view.Cert.DaysLeft, cfg.Windows)
			if win >= 0 {
				res.Certs++
				f := Finding{
					Kind: KindCert, AssetID: assets[i].ID, Port: view.Port,
					Fingerprint: view.Cert.Subject, WindowDays: win, DaysLeft: view.Cert.DaysLeft,
					Severity: certSeverity(view.Cert.DaysLeft, win),
					Detail:   certDetail(view, win),
					Open:     true, IP: assets[i].IP, Domain: assets[i].Domain,
				}
				alert, err := upsertFinding(db, &f, now, cfg.CooldownHours)
				if err != nil {
					return res, err
				}
				seen[findingKey(f)] = true
				if alert {
					alerts = append(alerts, f)
				}
			}
		}
		if view.Port > 0 && portSet[view.Port] {
			res.Ports++
			f := Finding{
				Kind: KindPort, AssetID: assets[i].ID, Port: view.Port,
				Fingerprint: view.Service, WindowDays: 0, DaysLeft: 0,
				Severity: "high", Detail: portDetail(view),
				Open: true, IP: assets[i].IP, Domain: assets[i].Domain,
			}
			alert, err := upsertFinding(db, &f, now, cfg.CooldownHours)
			if err != nil {
				return res, err
			}
			seen[findingKey(f)] = true
			if alert {
				alerts = append(alerts, f)
			}
		}
	}
	// Close findings that no longer apply.
	var openRows []Finding
	db.Where("open = ?", true).Find(&openRows)
	for _, row := range openRows {
		if !seen[findingKey(row)] {
			_ = db.Model(&Finding{}).Where("id = ?", row.ID).Update("open", false).Error
		}
	}
	res.NewAlerts = alerts
	var openN int64
	db.Model(&Finding{}).Where("open = ?", true).Count(&openN)
	res.Open = int(openN)
	return res, nil
}

func findingKey(f Finding) string {
	return f.Kind + ":" + strconv.FormatInt(f.AssetID, 10) + ":" + strconv.Itoa(f.Port)
}

func upsertFinding(db *gorm.DB, f *Finding, now time.Time, cooldownHours int) (alert bool, err error) {
	var cur Finding
	err = db.Where("kind = ? AND asset_id = ? AND port = ?", f.Kind, f.AssetID, f.Port).First(&cur).Error
	if err != nil && err != gorm.ErrRecordNotFound {
		return false, err
	}
	if err == gorm.ErrRecordNotFound {
		f.LastAlertedAt = &now
		f.AlertedWindow = f.WindowDays
		if err := db.Create(f).Error; err != nil {
			return false, err
		}
		return true, nil
	}
	tightened := f.Kind == KindCert && (cur.AlertedWindow < 0 || (f.WindowDays >= 0 && f.WindowDays < cur.AlertedWindow) || (f.WindowDays == 0 && cur.AlertedWindow != 0))
	cooled := cur.LastAlertedAt == nil || now.Sub(*cur.LastAlertedAt) >= time.Duration(cooldownHours)*time.Hour
	alert = !cur.Open || tightened || (cooled && f.Kind == KindCert && f.DaysLeft <= 7)
	updates := map[string]any{
		"fingerprint": f.Fingerprint, "window_days": f.WindowDays, "days_left": f.DaysLeft,
		"severity": f.Severity, "detail": f.Detail, "open": true,
	}
	if alert {
		updates["last_alerted_at"] = now
		updates["alerted_window"] = f.WindowDays
		f.LastAlertedAt = &now
		f.AlertedWindow = f.WindowDays
	} else {
		f.LastAlertedAt = cur.LastAlertedAt
		f.AlertedWindow = cur.AlertedWindow
	}
	f.ID = cur.ID
	f.CreatedAt = cur.CreatedAt
	if err := db.Model(&cur).Updates(updates).Error; err != nil {
		return false, err
	}
	return alert, nil
}

func certSeverity(days, window int) string {
	if days < 0 || window == 0 {
		return "critical"
	}
	if window <= 7 || days <= 7 {
		return "high"
	}
	if window <= 14 || days <= 14 {
		return "medium"
	}
	return "low"
}

func certDetail(v AssetView, window int) string {
	host := v.Domain
	if host == "" {
		host = v.IP
	}
	if v.Cert.DaysLeft < 0 {
		return "Certificate for " + host + " expired " + strconv.Itoa(-v.Cert.DaysLeft) + " day(s) ago"
	}
	return "Certificate for " + host + " expires in " + strconv.Itoa(v.Cert.DaysLeft) + " day(s)"
}

func portDetail(v AssetView) string {
	host := v.IP
	if v.Domain != "" {
		host = v.Domain
	}
	svc := v.Service
	if svc == "" {
		svc = "open"
	}
	return "Critical port " + strconv.Itoa(v.Port) + " (" + svc + ") is exposed on " + host
}

// ListOpen returns current findings, newest first, optionally filtered.
func ListOpen(db *gorm.DB, kind string, openOnly bool) ([]Finding, error) {
	q := db.Model(&Finding{})
	if openOnly {
		q = q.Where("open = ?", true)
	}
	if kind != "" {
		q = q.Where("kind = ?", kind)
	}
	var rows []Finding
	if err := q.Order("severity ASC, days_left ASC, id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return rows, nil
	}
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.AssetID)
	}
	var assets []model.Asset
	db.Select("id", "ip", "domain").Where("id IN ?", ids).Find(&assets)
	m := map[int64]model.Asset{}
	for _, a := range assets {
		m[a.ID] = a
	}
	for i := range rows {
		if a, ok := m[rows[i].AssetID]; ok {
			rows[i].IP = a.IP
			rows[i].Domain = a.Domain
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		si, sj := sevRank(rows[i].Severity), sevRank(rows[j].Severity)
		if si != sj {
			return si < sj
		}
		if rows[i].Kind == KindCert && rows[j].Kind == KindCert && rows[i].DaysLeft != rows[j].DaysLeft {
			return rows[i].DaysLeft < rows[j].DaysLeft
		}
		return rows[i].ID > rows[j].ID
	})
	return rows, nil
}

func sevRank(s string) int {
	switch strings.ToLower(s) {
	case "critical":
		return 0
	case "high":
		return 1
	case "medium":
		return 2
	default:
		return 3
	}
}

// Ensure import used.
var _ = clause.OnConflict{}
