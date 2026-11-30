package v1

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const exportMaxRows = 50000

type exportReq struct {
	Query  string  `json:"query"`
	IDs    []int64 `json:"ids"`
	Format string  `json:"format"`
	Scope  string  `json:"scope"` // filter | selected | task | project
	TaskID uint    `json:"task_id"`
}

func (h *AssetHandler) Export(c *gin.Context) {
	var req exportReq
	if c.Request.Method == http.MethodPost {
		_ = c.ShouldBindJSON(&req)
	}
	if req.Query == "" {
		req.Query = c.Query("query")
	}
	if req.Format == "" {
		req.Format = c.DefaultQuery("format", "csv")
	}
	if req.Scope == "" {
		req.Scope = c.DefaultQuery("scope", "filter")
	}
	if s := c.Query("ids"); s != "" && len(req.IDs) == 0 {
		for _, p := range strings.Split(s, ",") {
			n, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64)
			if err == nil && n > 0 {
				req.IDs = append(req.IDs, n)
			}
		}
	}
	if req.TaskID == 0 {
		if v, err := strconv.ParseUint(c.Query("task_id"), 10, 64); err == nil {
			req.TaskID = uint(v)
		}
	}
	assets, err := loadExportAssets(h.db, h, c, req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if u := auth.Current(c); u != nil && u.Role == auth.RoleProject {
		assets = filterAssetsByProject(h.db, u, assets)
	}
	views := assetsWithSourceTasks(h.db, assets)
	writeAssetExport(c, req.Format, views, "assets")
}

func loadExportAssets(db *gorm.DB, h *AssetHandler, c *gin.Context, req exportReq) ([]model.Asset, error) {
	if len(req.IDs) > 0 {
		if len(req.IDs) > exportMaxRows {
			req.IDs = req.IDs[:exportMaxRows]
		}
		var assets []model.Asset
		if err := db.Where("id IN ?", req.IDs).Order("id DESC").Find(&assets).Error; err != nil {
			return nil, err
		}
		return assets, nil
	}
	if req.TaskID > 0 {
		var assets []model.Asset
		if err := db.Table("assets").Distinct().
			Joins("JOIN asset_tasks ON asset_tasks.asset_id = assets.id").
			Where("asset_tasks.task_id = ?", req.TaskID).
			Order("assets.id DESC").Limit(exportMaxRows).Find(&assets).Error; err != nil {
			return nil, err
		}
		return assets, nil
	}
	if h == nil || h.svc == nil {
		return nil, fmt.Errorf("export is not available")
	}
	assets, _, err := scopedAssetService(h, c).QueryAssets(req.Query, 0, exportMaxRows)
	return assets, err
}

func filterAssetsByProject(db *gorm.DB, u *auth.User, assets []model.Asset) []model.Asset {
	if len(assets) == 0 {
		return assets
	}
	ids := make([]int64, len(assets))
	for i, a := range assets {
		ids[i] = a.ID
	}
	var rows []node.AssetTask
	db.Where("asset_id IN ? AND project_id IN ?", ids, u.ProjectIDs()).Find(&rows)
	ok := map[int64]bool{}
	for _, r := range rows {
		ok[r.AssetID] = true
	}
	out := make([]model.Asset, 0, len(assets))
	for _, a := range assets {
		if ok[a.ID] {
			out = append(out, a)
		}
	}
	return out
}

func writeAssetExport(c *gin.Context, format string, views []assetView, prefix string) {
	format = strings.ToLower(strings.TrimSpace(format))
	name := fmt.Sprintf("%s-%s", prefix, time.Now().Format("20060102-150405"))
	switch format {
	case "json":
		c.Header("Content-Disposition", `attachment; filename="`+name+`.json"`)
		c.JSON(http.StatusOK, gin.H{"total": len(views), "list": views})
	default: // csv
		c.Header("Content-Type", "text/csv; charset=utf-8")
		c.Header("Content-Disposition", `attachment; filename="`+name+`.csv"`)
		c.Status(http.StatusOK)
		w := csv.NewWriter(c.Writer)
		_ = w.Write([]string{"id", "ip", "domain", "port", "service", "title", "tags", "country", "province", "sensitive", "api", "urls", "js", "vulns", "created_at", "updated_at"})
		for _, v := range views {
			port, service, title := contextBits(v.Context)
			_ = w.Write([]string{
				strconv.FormatInt(v.ID, 10), v.IP, v.Domain, strconv.Itoa(port), service, title, v.Tags,
				v.Country, v.Province,
				strconv.Itoa(v.Counts.Sensitive), strconv.Itoa(v.Counts.API), strconv.Itoa(v.Counts.URLs),
				strconv.Itoa(v.Counts.JS), strconv.Itoa(v.Counts.Vulns),
				v.CreateTime.Format(time.RFC3339), v.UpdateTime.Format(time.RFC3339),
			})
		}
		w.Flush()
	}
}

func contextBits(ctx string) (port int, service, title string) {
	if ctx == "" {
		return 0, "", ""
	}
	var raw map[string]any
	if json.Unmarshal([]byte(ctx), &raw) != nil {
		return 0, "", ""
	}
	switch p := raw["port"].(type) {
	case float64:
		port = int(p)
	case string:
		port, _ = strconv.Atoi(p)
	}
	service, _ = raw["service"].(string)
	title, _ = raw["title"].(string)
	return
}

// TaskExport streams a full CSV/JSON dump of a task's assets, plus the existing report formats.
func (h *ReportHandler) TaskExport(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid id"})
		return
	}
	var task node.ScanTask
	if err := h.db.First(&task, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Task not found"})
		return
	}
	if !taskVisible(c, &task) {
		return
	}
	format := strings.ToLower(c.DefaultQuery("format", "csv"))
	if format == "xlsx" || format == "pdf" {
		h.export(c, false)
		return
	}
	var assets []model.Asset
	if err := h.db.Table("assets").Distinct().
		Joins("JOIN asset_tasks ON asset_tasks.asset_id = assets.id").
		Where("asset_tasks.task_id = ?", id).
		Order("assets.id DESC").Limit(exportMaxRows).Find(&assets).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to export"})
		return
	}
	writeAssetExport(c, format, assetsWithSourceTasks(h.db, assets), fmt.Sprintf("task-%d", id))
}


func (h *ReportHandler) ProjectExport(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid id"})
		return
	}
	if !auth.CanAccessProject(c, uint(id)) {
		c.JSON(http.StatusForbidden, gin.H{"error": "You do not have access to this project"})
		return
	}
	format := strings.ToLower(c.DefaultQuery("format", "csv"))
	if format == "xlsx" || format == "pdf" {
		h.export(c, true)
		return
	}
	var assets []model.Asset
	if err := h.db.Table("assets").Distinct().
		Joins("JOIN asset_tasks ON asset_tasks.asset_id = assets.id").
		Where("asset_tasks.project_id = ?", id).
		Order("assets.id DESC").Limit(exportMaxRows).Find(&assets).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to export"})
		return
	}
	writeAssetExport(c, format, assetsWithSourceTasks(h.db, assets), fmt.Sprintf("project-%d", id))
}
