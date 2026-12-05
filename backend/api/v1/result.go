package v1

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type ResultHandler struct {
	db *gorm.DB
}

func NewResultHandler(db *gorm.DB) *ResultHandler {
	return &ResultHandler{db}
}

func (h *ResultHandler) RegisterRoutes(r gin.IRouter) {
	r.GET("/scan-tasks/:id/assets", h.taskAssets)
	r.GET("/scan-tasks/:id/vulns", h.taskVulns)
	r.GET("/projects/:id/assets", h.projectAssets)
	r.GET("/projects/:id/vulns", h.projectVulns)
	r.GET("/projects/:id/stats", h.projectStats)
}

func idParam(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ID"})
		return 0, false
	}
	return id, true
}

type sourceTask struct {
	TaskID    uint       `json:"task_id"`
	Name      string     `json:"name"`
	FirstSeen *time.Time `json:"first_seen"`
}

type assetView struct {
	model.Asset
	SourceTasks []sourceTask `json:"source_tasks"`
	Counts      assetCounts  `json:"counts"`
}

// assetCounts are per-asset scan result totals shown as list columns.
// Sensitive/API/JS come from the arrays stored in assets.context; URL totals
// come from asset_web_results (directory scan + crawler) in one grouped query.
type assetCounts struct {
	Sensitive int `json:"sensitive"`
	API       int `json:"api"`
	JS        int `json:"js"`
	URLs      int `json:"urls"`
	DirScan   int `json:"dirscan"`
	Spider    int `json:"spider"`
	Vulns     int `json:"vulns"`
}

func countNonEmpty(items []any) int {
	n := 0
	for _, it := range items {
		if s, ok := it.(string); ok && s == "" {
			continue
		}
		if it == nil {
			continue
		}
		n++
	}
	return n
}

func loadAssetCounts(db *gorm.DB, assets []model.Asset) map[int64]assetCounts {
	out := make(map[int64]assetCounts, len(assets))
	ids := make([]int64, 0, len(assets))
	for i := range assets {
		a := &assets[i]
		ids = append(ids, a.ID)
		var ctx struct {
			Secret  []any `json:"secret"`
			URLInfo []any `json:"urlinfo"`
			JSInfo  []any `json:"jsinfo"`
		}
		if a.Context != "" {
			_ = json.Unmarshal([]byte(a.Context), &ctx)
		}
		out[a.ID] = assetCounts{Sensitive: countNonEmpty(ctx.Secret), API: countNonEmpty(ctx.URLInfo), JS: countNonEmpty(ctx.JSInfo)}
	}
	if db == nil || len(ids) == 0 {
		return out
	}
	var rows []struct {
		AssetID int64
		Kind    string
		N       int
	}
	db.Table("asset_web_results").
		Select("asset_id, kind, COUNT(*) AS n").
		Where("asset_id IN ? AND kind IN ?", ids, []string{"dirscan", "spider"}).
		Group("asset_id, kind").Scan(&rows)
	for _, r := range rows {
		c := out[r.AssetID]
		switch r.Kind {
		case "dirscan":
			c.DirScan = r.N
		case "spider":
			c.Spider = r.N
		}
		c.URLs = c.DirScan + c.Spider
		out[r.AssetID] = c
	}
	var vrows []struct {
		AssetsID int64
		N        int
	}
	db.Table("vuln_assets").
		Select("assets_id, COUNT(DISTINCT vuln_id) AS n").
		Where("assets_id IN ?", ids).
		Group("assets_id").Scan(&vrows)
	for _, r := range vrows {
		c := out[r.AssetsID]
		c.Vulns = r.N
		out[r.AssetsID] = c
	}
	return out
}

func loadSourceTasks(db *gorm.DB, assetIDs []int64) map[int64][]sourceTask {
	out := map[int64][]sourceTask{}
	if db == nil || len(assetIDs) == 0 {
		return out
	}
	var rows []struct {
		AssetID   int64
		TaskID    uint
		Name      string
		FirstSeen *time.Time
	}
	db.Table("asset_tasks").
		Select("asset_tasks.asset_id, scan_tasks.id AS task_id, scan_tasks.name AS name, asset_tasks.first_seen").
		Joins("LEFT JOIN scan_tasks ON scan_tasks.id = asset_tasks.task_id").
		Where("asset_tasks.asset_id IN ?", assetIDs).
		Order("asset_tasks.first_seen ASC").Scan(&rows)
	for _, r := range rows {
		out[r.AssetID] = append(out[r.AssetID], sourceTask{TaskID: r.TaskID, Name: r.Name, FirstSeen: r.FirstSeen})
	}
	return out
}

func assetsWithSourceTasks(db *gorm.DB, assets []model.Asset) []assetView {
	ids := make([]int64, 0, len(assets))
	for i := range assets {
		ids = append(ids, assets[i].ID)
	}
	src := loadSourceTasks(db, ids)
	counts := loadAssetCounts(db, assets)
	list := make([]assetView, 0, len(assets))
	for i := range assets {
		list = append(list, assetView{Asset: assets[i], SourceTasks: src[assets[i].ID], Counts: counts[assets[i].ID]})
	}
	return list
}

func (h *ResultHandler) taskAssets(c *gin.Context) {
	taskID, ok := idParam(c)
	if !ok {
		return
	}
	var task node.ScanTask
	if err := h.db.First(&task, taskID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Task not found"})
		return
	}
	if !taskVisible(c, &task) {
		return
	}
	var assets []model.Asset
	if err := h.db.Table("assets").Distinct().
		Joins("JOIN asset_tasks ON asset_tasks.asset_id = assets.id").
		Where("asset_tasks.task_id = ?", taskID).
		Order("assets.id DESC").Find(&assets).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	list := assetsWithSourceTasks(h.db, assets)
	c.JSON(http.StatusOK, gin.H{"list": list, "total": len(list)})
}

func (h *ResultHandler) taskVulns(c *gin.Context) {
	taskID, ok := idParam(c)
	if !ok {
		return
	}
	var task node.ScanTask
	if err := h.db.First(&task, taskID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Task not found"})
		return
	}
	if !taskVisible(c, &task) {
		return
	}
	var vulns []model.Vuln
	if err := h.db.Table("vuln").Distinct().
		Joins("JOIN vuln_tasks ON vuln_tasks.vuln_id = vuln.id").
		Where("vuln_tasks.task_id = ?", taskID).
		Order("vuln.id DESC").Find(&vulns).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"list": vulns, "total": len(vulns)})
}

func (h *ResultHandler) projectAssets(c *gin.Context) {
	projectID, ok := idParam(c)
	if !ok {
		return
	}
	if !auth.CanAccessProject(c, uint(projectID)) {
		c.JSON(http.StatusForbidden, gin.H{"error": "You do not have access to this project"})
		return
	}
	var assets []model.Asset
	if err := h.db.Table("assets").Distinct().
		Joins("JOIN asset_tasks ON asset_tasks.asset_id = assets.id").
		Where("asset_tasks.project_id = ?", projectID).
		Order("assets.id DESC").Find(&assets).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	list := assetsWithSourceTasks(h.db, assets)
	c.JSON(http.StatusOK, gin.H{"list": list, "total": len(list)})
}

func (h *ResultHandler) projectVulns(c *gin.Context) {
	projectID, ok := idParam(c)
	if !ok {
		return
	}
	if !auth.CanAccessProject(c, uint(projectID)) {
		c.JSON(http.StatusForbidden, gin.H{"error": "You do not have access to this project"})
		return
	}
	var vulns []model.Vuln
	if err := h.db.Table("vuln").Distinct().
		Joins("JOIN vuln_tasks ON vuln_tasks.vuln_id = vuln.id").
		Where("vuln_tasks.project_id = ?", projectID).
		Order("vuln.id DESC").Find(&vulns).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"list": vulns, "total": len(vulns)})
}

func (h *ResultHandler) projectStats(c *gin.Context) {
	projectID, ok := idParam(c)
	if !ok {
		return
	}
	if !auth.CanAccessProject(c, uint(projectID)) {
		c.JSON(http.StatusForbidden, gin.H{"error": "You do not have access to this project"})
		return
	}
	var total, running, completed, failed int64
	h.db.Table("scan_tasks").Where("project_id = ?", projectID).Count(&total)
	h.db.Table("scan_tasks").Where("project_id = ? AND status IN ?", projectID, []string{"running", "dispatched", "pending"}).Count(&running)
	h.db.Table("scan_tasks").Where("project_id = ? AND status = ?", projectID, "completed").Count(&completed)
	h.db.Table("scan_tasks").Where("project_id = ? AND status = ?", projectID, "failed").Count(&failed)

	var assets, vulns, domains, ips int64
	h.db.Table("assets").
		Joins("JOIN asset_tasks ON asset_tasks.asset_id = assets.id").
		Where("asset_tasks.project_id = ?", projectID).Distinct("assets.id").Count(&assets)
	h.db.Table("assets").
		Joins("JOIN asset_tasks ON asset_tasks.asset_id = assets.id").
		Where("asset_tasks.project_id = ? AND assets.domain <> ''", projectID).Distinct("assets.domain").Count(&domains)
	h.db.Table("assets").
		Joins("JOIN asset_tasks ON asset_tasks.asset_id = assets.id").
		Where("asset_tasks.project_id = ? AND assets.ip <> ''", projectID).Distinct("assets.ip").Count(&ips)
	h.db.Table("vuln").
		Joins("JOIN vuln_tasks ON vuln_tasks.vuln_id = vuln.id").
		Where("vuln_tasks.project_id = ?", projectID).Distinct("vuln.id").Count(&vulns)

	c.JSON(http.StatusOK, gin.H{
		"tasks":   gin.H{"total": total, "running": running, "completed": completed, "failed": failed},
		"assets":  assets,
		"domains": domains,
		"ips":     ips,
		"vulns":   vulns,
	})
}
