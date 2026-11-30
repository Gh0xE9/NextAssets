package v1

import (
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/Gh0xE9/NextAssets/backend/biz/watch"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type WatchHandler struct{ db *gorm.DB }

func NewWatchHandler(db *gorm.DB) *WatchHandler { return &WatchHandler{db: db} }

func (h *WatchHandler) RegisterRoutes(r gin.IRoutes) {
	r.GET("/watch", h.Get)
	r.GET("/watch/findings", h.Findings)
	r.POST("/watch/run", h.Run)
}

func (h *WatchHandler) Get(c *gin.Context) {
	cfg := watch.LoadConfig(h.db)
	var open, certs, ports int64
	h.db.Model(&watch.Finding{}).Where("open = ?", true).Count(&open)
	h.db.Model(&watch.Finding{}).Where("open = ? AND kind = ?", true, watch.KindCert).Count(&certs)
	h.db.Model(&watch.Finding{}).Where("open = ? AND kind = ?", true, watch.KindPort).Count(&ports)
	c.JSON(http.StatusOK, gin.H{
		"enabled": cfg.Enabled, "interval_min": cfg.IntervalMin,
		"cert_windows": cfg.Windows, "critical_ports": cfg.CriticalPorts,
		"alert_cooldown_hours": cfg.CooldownHours,
		"open": open, "certs": certs, "critical_ports_open": ports,
	})
}

func (h *WatchHandler) Findings(c *gin.Context) {
	kind := c.Query("kind")
	openOnly := c.DefaultQuery("open", "1") != "0"
	rows, err := watch.ListOpen(h.db, kind, openOnly)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list findings"})
		return
	}
	if ids, ok := auth.ProjectScope(c); ok {
		rows = filterFindingsByProjects(h.db, rows, ids)
	}
	c.JSON(http.StatusOK, gin.H{"items": rows, "total": len(rows)})
}

func (h *WatchHandler) Run(c *gin.Context) {
	res, err := runWatch(h.db, time.Now().UTC())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Watch evaluation failed"})
		return
	}
	c.JSON(http.StatusOK, res)
}

func runWatch(db *gorm.DB, now time.Time) (watch.EvalResult, error) {
	res, err := watch.Evaluate(db, now)
	if err != nil {
		return res, err
	}
	var certN, portN int
	var certPrev, portPrev []string
	for _, f := range res.NewAlerts {
		if f.Kind == watch.KindCert {
			certN++
			if len(certPrev) < 5 {
				certPrev = append(certPrev, f.Detail)
			}
		} else {
			portN++
			if len(portPrev) < 5 {
				portPrev = append(portPrev, f.Detail)
			}
		}
	}
	if certN > 0 {
		node.NotifyWatchAlerts(db, "cert", certN, strings.Join(certPrev, "\n"))
	}
	if portN > 0 {
		node.NotifyWatchAlerts(db, "port", portN, strings.Join(portPrev, "\n"))
	}
	return res, nil
}

// StartWatchRunner evaluates known assets on the configured interval.
func StartWatchRunner(db *gorm.DB) {
	go func() {
		// First pass a minute after boot so startup is not delayed.
		timer := time.NewTimer(time.Minute)
		for {
			<-timer.C
			cfg := watch.LoadConfig(db)
			wait := time.Duration(cfg.IntervalMin) * time.Minute
			if wait < 15*time.Minute {
				wait = 15 * time.Minute
			}
			if cfg.Enabled {
				if _, err := runWatch(db, time.Now().UTC()); err != nil {
					log.Printf("watch evaluate: %v", err)
				}
			}
			timer.Reset(wait)
		}
	}()
}


func filterFindingsByProjects(db *gorm.DB, rows []watch.Finding, projectIDs []uint) []watch.Finding {
	if len(rows) == 0 {
		return rows
	}
	if len(projectIDs) == 0 {
		return []watch.Finding{}
	}
	aids := make([]int64, 0, len(rows))
	for _, r := range rows {
		aids = append(aids, r.AssetID)
	}
	var allowed []int64
	db.Model(&node.AssetTask{}).Where("asset_id IN ? AND project_id IN ?", aids, projectIDs).Distinct("asset_id").Pluck("asset_id", &allowed)
	ok := map[int64]bool{}
	for _, id := range allowed {
		ok[id] = true
	}
	out := make([]watch.Finding, 0, len(rows))
	for _, r := range rows {
		if ok[r.AssetID] {
			out = append(out, r)
		}
	}
	return out
}
