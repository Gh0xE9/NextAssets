package v1

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	data "github.com/Gh0xE9/NextAssets/backend/db"
	"gorm.io/gorm"

	"github.com/gin-gonic/gin"
)

type CompatHandler struct {
	db        *gorm.DB
	dashboard *DashboardHandler
	assets    *AssetHandler
}

func NewCompatHandler(db *gorm.DB, dashboard *DashboardHandler, assets *AssetHandler) *CompatHandler {
	return &CompatHandler{db: db, dashboard: dashboard, assets: assets}
}

func (h *CompatHandler) RegisterRoutes(r gin.IRouter) {
	
	d := r.Group("/dashboard")
	h.dashboard.RegisterRoutes(d)

	a := r.Group("/assets")
	a.POST("/query", func(c *gin.Context) { c.Request.URL.Path = "/api/v1/assets/query"; h.assets.QueryAssets(c) })
	a.GET("", func(c *gin.Context) {
		
		
		q := strings.TrimSpace(c.Query("q"))
		page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
		pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "50"))
		if page < 1 {
			page = 1
		}
		if pageSize <= 0 || pageSize > 200 {
			pageSize = 50
		}
		query := h.db.Model(&model.Asset{})
		if pids, scoped := auth.ProjectScope(c); scoped {
			if len(pids) == 0 {
				c.JSON(http.StatusOK, gin.H{"assets": []model.Asset{}, "total": 0, "page": page, "page_size": pageSize})
				return
			}
			query = query.Where("EXISTS (SELECT 1 FROM asset_tasks at2 WHERE at2.asset_id = assets.id AND at2.project_id IN ?)", pids)
		}
		if q != "" {
			if m := regexp.MustCompile(`^(\w+)\s*=\s*"?"?([^"\s]+)"?"?$`).FindStringSubmatch(q); m != nil {
				switch strings.ToLower(m[1]) {
				case "ip":
					query = query.Where("ip = ?", m[2])
				case "domain":
					query = query.Where("domain = ?", m[2])
				case "country":
					query = query.Where("country = ?", m[2])
				case "hash":
					query = query.Where("hash = ?", m[2])
				default:
					query = query.Where("ip = ? OR domain = ?", m[2], m[2])
				}
			} else {
				like := "%" + q + "%"
				query = query.Where("ip ILIKE ? OR domain ILIKE ? OR context ILIKE ?", like, like, like)
			}
		}
		var total int64
		query.Count(&total)
		var assets []model.Asset
		query.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&assets)
		c.JSON(http.StatusOK, gin.H{"assets": assets, "total": total, "page": page, "page_size": pageSize})
	})
	a.GET("/overview", func(c *gin.Context) {
		pids, scoped := auth.ProjectScope(c)
		if scoped && len(pids) == 0 {
			c.JSON(http.StatusOK, gin.H{
				"total":         0,
				"vulnerability": gin.H{"total": 0, "critical": 0, "high": 0, "medium": 0, "low": 0},
				"results":       gin.H{"sensitive": 0, "api": 0, "js": 0, "urls": 0},
			})
			return
		}
		buildAsset := func() *gorm.DB {
			q := h.db.Table("assets").Joins("JOIN asset_tasks ON asset_tasks.asset_id = assets.id")
			if scoped {
				q = q.Where("asset_tasks.project_id IN ?", pids)
			}
			if ps := c.Query("project_id"); ps != "" {
				q = q.Where("asset_tasks.project_id = ?", ps)
			}
			if ts := c.Query("task_id"); ts != "" {
				q = q.Where("asset_tasks.task_id = ?", ts)
			}
			return q
		}
		buildVuln := func(riskAliases []string) *gorm.DB {
			q := h.db.Table("vuln").Joins("JOIN vuln_tasks ON vuln_tasks.vuln_id = vuln.id")
			if scoped {
				q = q.Where("vuln_tasks.project_id IN ?", pids)
			}
			if ps := c.Query("project_id"); ps != "" {
				q = q.Where("vuln_tasks.project_id = ?", ps)
			}
			if ts := c.Query("task_id"); ts != "" {
				q = q.Where("vuln_tasks.task_id = ?", ts)
			}
			if len(riskAliases) > 0 {
				q = q.Where("LOWER(vuln.risk) IN ?", riskAliases)
			}
			return q
		}
		var assetTotal, vulnTotal, high, medium, low, critical int64
		buildAsset().Distinct("assets.id").Count(&assetTotal)
		buildVuln(nil).Distinct("vuln.id").Count(&vulnTotal)
		buildVuln([]string{"critical", "危急", "严重"}).Distinct("vuln.id").Count(&critical)
		buildVuln([]string{"high", "高", "高危"}).Distinct("vuln.id").Count(&high)
		buildVuln([]string{"medium", "中", "中危"}).Distinct("vuln.id").Count(&medium)
		buildVuln([]string{"low", "低", "低危"}).Distinct("vuln.id").Count(&low)
		// Scan result totals over the same asset scope, aggregated in SQL.
		var rc struct {
			Sensitive int64
			API       int64
			JS        int64
		}
		ids := buildAsset().Distinct("assets.id").Select("assets.id")
		arr := func(key string) string {
			return "(SELECT COUNT(*) FROM jsonb_array_elements_text(CASE WHEN jsonb_typeof(c->'" + key + "') = 'array' THEN c->'" + key + "' ELSE '[]'::jsonb END) e WHERE e <> '')"
		}
		h.db.Raw("SELECT COALESCE(SUM("+arr("secret")+"),0) AS sensitive, COALESCE(SUM("+arr("urlinfo")+"),0) AS api, COALESCE(SUM("+arr("jsinfo")+"),0) AS js "+
			"FROM (SELECT CASE WHEN context IS JSON OBJECT THEN context::jsonb ELSE '{}'::jsonb END AS c FROM assets WHERE id IN (?)) s", ids).Scan(&rc)
		var urlTotal int64
		h.db.Table("asset_web_results").Where("kind IN ? AND asset_id IN (?)", []string{"dirscan", "spider"}, ids).Count(&urlTotal)
		c.JSON(http.StatusOK, gin.H{
			"total":         assetTotal,
			"vulnerability": gin.H{"total": vulnTotal, "critical": critical, "high": high, "medium": medium, "low": low},
			"results":       gin.H{"sensitive": rc.Sensitive, "api": rc.API, "js": rc.JS, "urls": urlTotal},
		})
	})
	a.GET("/status", func(c *gin.Context) { emptyArray(c) })
	
	a.GET("/notes", func(c *gin.Context) {
		page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
		pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
		if page < 1 {
			page = 1
		}
		if pageSize <= 0 || pageSize > 200 {
			pageSize = 20
		}
		q := h.db.Model(&model.Asset{}).Where("note IS NOT NULL AND note <> ''")
		if pids, scoped := auth.ProjectScope(c); scoped {
			if len(pids) == 0 {
				c.JSON(http.StatusOK, gin.H{"total": 0, "page": page, "page_size": pageSize, "items": []gin.H{}})
				return
			}
			q = q.Where("EXISTS (SELECT 1 FROM asset_tasks at2 WHERE at2.asset_id = assets.id AND at2.project_id IN ?)", pids)
		}
		if kw := strings.TrimSpace(c.Query("q")); kw != "" {
			like := "%" + kw + "%"
			q = q.Where("ip ILIKE ? OR domain ILIKE ? OR note ILIKE ? OR context ILIKE ?", like, like, like, like)
		}
		var total int64
		q.Count(&total)
		var rows []model.Asset
		q.Order("update_time DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows)
		items := make([]gin.H, 0, len(rows))
		for _, r := range rows {
			ctx := map[string]any{}
			_ = json.Unmarshal([]byte(r.Context), &ctx)
			items = append(items, gin.H{
				"id": r.ID, "ip": r.IP, "domain": r.Domain, "note": r.Note, "tags": r.Tags,
				"title": ctx["title"], "port": ctx["port"], "service": ctx["service"], "url": ctx["url"],
				"update_time": r.UpdateTime,
			})
		}
		c.JSON(http.StatusOK, gin.H{"total": total, "page": page, "page_size": pageSize, "items": items})
	})
	
	a.GET("/:id", func(c *gin.Context) {
		idNum, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || idNum <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ID"})
			return
		}
		if !assetVisible(c, h.db, idNum) {
			return
		}
		var asset model.Asset
		if err := h.db.First(&asset, idNum).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "Asset not found"})
			return
		}
		ctx := map[string]any{}
		_ = json.Unmarshal([]byte(asset.Context), &ctx)
		view := gin.H{
			"id": asset.ID, "ip": asset.IP, "domain": asset.Domain, "tags": asset.Tags, "hash": asset.Hash,
			"context": asset.Context, "status": asset.Status, "note": asset.Note,
			"create_time": asset.CreateTime, "update_time": asset.UpdateTime,
			"country": asset.Country, "country_icon": asset.CountryIcon, "province": asset.Province,
			"country_en": asset.CountryEn, "country_code": asset.CountryCode,
			"created_at": asset.CreateTime, "updated_at": asset.UpdateTime,
		}
		for _, k := range []string{"title", "url", "service", "server", "status_code", "finger", "icon_hash", "asn"} {
			if v, ok := ctx[k]; ok && v != "" {
				view[k] = v
			}
		}
		if p, ok := ctx["port"]; ok {
			view["port"] = p
		}
		if shot, _ := ctx["screenshot"].(string); strings.HasPrefix(shot, "data:image/") {
			view["screenshot_path"] = fmt.Sprintf("/api/assets/%d/screenshot", asset.ID)
		}
		c.JSON(http.StatusOK, gin.H{"asset": view, "api_endpoints": []any{}, "sensitive_infos": []any{}})
	})
	
	a.GET("/:id/screenshot", func(c *gin.Context) {
		idNum, ok := idParam(c)
		if !ok || !assetVisible(c, h.db, idNum) {
			return
		}
		ctx := h.assetContext(c.Param("id"))
		shot, _ := ctx["screenshot"].(string)
		meta, b64, ok := strings.Cut(shot, ",")
		if !ok || !strings.HasPrefix(meta, "data:image/") || !strings.HasSuffix(meta, ";base64") {
			c.JSON(http.StatusNotFound, gin.H{"error": "This asset has no screenshot"})
			return
		}
		img, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "The screenshot data is corrupted"})
			return
		}
		mime := strings.TrimSuffix(strings.TrimPrefix(meta, "data:"), ";base64")
		if mime != "image/jpeg" && mime != "image/png" && mime != "image/webp" {
			mime = "application/octet-stream"
		}
		c.Header("Cache-Control", "private, max-age=3600")
		c.Header("X-Content-Type-Options", "nosniff")
		c.Data(http.StatusOK, mime, img)
	})
	
	a.PUT("/:id/note", func(c *gin.Context) {
		idNum, ok := idParam(c)
		if !ok || !assetVisible(c, h.db, idNum) {
			return
		}
		var req struct {
			Note *string `json:"note"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
			return
		}
		note := ""
		if req.Note != nil {
			note = strings.TrimSpace(*req.Note)
		}
		if len([]rune(note)) > 2000 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Notes cannot exceed 2000 characters"})
			return
		}
		res := h.db.Model(&model.Asset{}).Where("id = ?", idNum).UpdateColumns(map[string]any{
			"note":        note,
			"update_time": time.Now(),
		})
		if res.Error != nil || res.RowsAffected == 0 {
			c.JSON(http.StatusNotFound, gin.H{"error": "Asset not found"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "Note saved", "note": note})
	})
	a.GET("/:id/changes", func(c *gin.Context) {
		idNum, ok := idParam(c)
		if !ok || !assetVisible(c, h.db, idNum) {
			return
		}
		var rows []node.AssetChange
		h.db.Where("asset_id = ?", idNum).Order("id DESC").Limit(200).Find(&rows)
		out := make([]gin.H, 0, len(rows))
		for _, r := range rows {
			diff := gin.H{}
			switch r.ChangeType {
			case "title_change":
				diff["title"] = gin.H{"old": r.OldValue, "new": r.NewValue}
			case "new_port":
				diff["port"] = gin.H{"old": nil, "new": r.NewValue}
			case "offline", "online":
				diff["status"] = gin.H{"old": r.OldValue, "new": r.NewValue}
			}
			out = append(out, gin.H{"id": r.ID, "asset_id": r.AssetID, "change_type": r.ChangeType, "label": node.ChangeLabel(reqLang(c), r.ChangeType),
				"task_id": r.TaskID, "project_id": r.ProjectID, "ip": r.IP, "port": r.Port, "diff": diff, "created_at": r.CreatedAt})
		}
		c.JSON(http.StatusOK, out)
	})
	
	a.GET("/:id/snapshots", func(c *gin.Context) {
		if idNum, ok := idParam(c); !ok || !assetVisible(c, h.db, idNum) {
			return
		}
		c.JSON(http.StatusOK, h.assetSnapshots(c.Param("id")))
	})
	a.GET("/:id/api-endpoints", func(c *gin.Context) {
		if idNum, ok := idParam(c); !ok || !assetVisible(c, h.db, idNum) {
			return
		}
		c.JSON(http.StatusOK, h.assetStringList(c.Param("id"), "urlinfo"))
	})
	a.GET("/:id/js-endpoints", func(c *gin.Context) {
		if idNum, ok := idParam(c); !ok || !assetVisible(c, h.db, idNum) {
			return
		}
		c.JSON(http.StatusOK, h.assetStringList(c.Param("id"), "jsinfo"))
	})
	a.GET("/:id/js-intel", func(c *gin.Context) {
		if idNum, ok := idParam(c); !ok || !assetVisible(c, h.db, idNum) {
			return
		}
		ctx := h.assetContext(c.Param("id"))
		c.JSON(http.StatusOK, gin.H{"summary": ctx["finger"], "js_files": ctx["urlinfo"]})
	})
	a.GET("/:id/sensitive-infos", func(c *gin.Context) {
		if idNum, ok := idParam(c); !ok || !assetVisible(c, h.db, idNum) {
			return
		}
		c.JSON(http.StatusOK, h.assetStringList(c.Param("id"), "secret"))
	})
	a.GET("/:id/fingerprints", func(c *gin.Context) {
		if idNum, ok := idParam(c); !ok || !assetVisible(c, h.db, idNum) {
			return
		}
		ctx := h.assetContext(c.Param("id"))
		finger, _ := ctx["finger"].(string)
		out := []gin.H{}
		if finger != "" && finger != "待扩展" {
			for _, part := range strings.Split(finger, ",") {
				part = strings.TrimSpace(part)
				if part != "" {
					out = append(out, gin.H{"name": part, "product": part})
				}
			}
		}
		c.JSON(http.StatusOK, out)
	})
	
	a.GET("/:id/directory-scans", func(c *gin.Context) {
		if idNum, ok := idParam(c); !ok || !assetVisible(c, h.db, idNum) {
			return
		}
		c.JSON(http.StatusOK, node.ListWebResults(h.db, c.Param("id"), "dirscan"))
	})
	a.GET("/:id/spider-results", func(c *gin.Context) {
		if idNum, ok := idParam(c); !ok || !assetVisible(c, h.db, idNum) {
			return
		}
		c.JSON(http.StatusOK, node.ListWebResults(h.db, c.Param("id"), "spider"))
	})
	a.GET("/:id/cors", func(c *gin.Context) {
		if idNum, ok := idParam(c); !ok || !assetVisible(c, h.db, idNum) {
			return
		}
		c.JSON(http.StatusOK, node.ListWebResults(h.db, c.Param("id"), "cors"))
	})
	a.GET("/:id/js-source-maps", func(c *gin.Context) {
		if idNum, ok := idParam(c); !ok || !assetVisible(c, h.db, idNum) {
			return
		}
		c.JSON(http.StatusOK, node.ListWebResults(h.db, c.Param("id"), "sourcemap"))
	})
	
	a.DELETE("/:id", func(c *gin.Context) {
		idNum, ok := idParam(c)
		if !ok || !assetVisible(c, h.db, idNum) {
			return
		}
		var asset model.Asset
		if err := h.db.First(&asset, idNum).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "Asset not found"})
			return
		}
		h.db.Delete(&asset)
		h.db.Exec("DELETE FROM asset_tasks WHERE asset_id = ?", idNum)
		h.db.Exec("DELETE FROM asset_web_results WHERE asset_id = ?", idNum)
		c.JSON(http.StatusOK, gin.H{"message": "Deleted"})
	})
	
	a.POST("/:id/rescan", func(c *gin.Context) {
		idNum, ok := idParam(c)
		if !ok || !assetVisible(c, h.db, idNum) {
			return
		}
		var asset model.Asset
		if err := h.db.First(&asset, idNum).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "Asset not found"})
			return
		}
		target := strings.TrimSpace(asset.IP)
		if target == "" {
			target = strings.TrimSpace(asset.Domain)
		}
		if target == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Asset has no scannable target"})
			return
		}
		var projectID *uint
		var row struct{ ProjectID *uint }
		if h.db.Table("asset_tasks").Select("project_id").Where("asset_id = ? AND project_id IS NOT NULL", idNum).Order("id DESC").Limit(1).Scan(&row).Error == nil {
			projectID = row.ProjectID
		}
		pub := node.NewPublisher(h.db, data.JS())
		task, err := pub.CreateTask(&node.TaskRequest{
			Name:       "Asset rescan " + target,
			ProjectID:  projectID,
			Targets:    []string{target},
			Ports:      "1-10000",
			Threads:    100,
			Screenshot: true,
			TimeoutSec: 3600,
			Engine:     "nextassets",
		})
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "Rescan task dispatched", "task_id": task.ID})
	})
	a.POST("/batch-screenshot", func(c *gin.Context) { c.JSON(200, gin.H{"message": "Feature not enabled"}) })
	a.POST("/cleanup/orphans", func(c *gin.Context) { c.JSON(200, gin.H{"message": "Feature not enabled"}) })

	
	
	r.GET("/projects", func(c *gin.Context) {
		var projects []node.Project
		auth.ScopeProjects(h.db.Model(&node.Project{}), c, "id").Order("id DESC").Find(&projects)
		out := make([]gin.H, 0, len(projects))
		for _, p := range projects {
			var n int64
			h.db.Model(&node.ScanTask{}).Where("project_id = ?", p.ID).Count(&n)
			out = append(out, gin.H{"id": p.ID, "name": p.Name, "description": p.Description, "token_usage": 0, "task_count": n})
		}
		c.JSON(http.StatusOK, out)
	})
	r.POST("/projects", func(c *gin.Context) { c.JSON(200, gin.H{"message": "Feature not enabled"}) })
	
	r.GET("/tasks", func(c *gin.Context) {
		var tasks []node.ScanTask
		q := auth.ScopeProjects(h.db.Model(&node.ScanTask{}), c, "project_id").Order("id DESC")
		if ps := c.Query("project_id"); ps != "" {
			q = q.Where("project_id = ?", ps)
		}
		q.Limit(200).Find(&tasks)
		out := make([]gin.H, 0, len(tasks))
		for _, t := range tasks {
			out = append(out, legacyTaskShape(h.db, t))
		}
		c.JSON(http.StatusOK, out)
	})
	r.POST("/tasks", func(c *gin.Context) { c.JSON(200, gin.H{"message": "Feature not enabled"}) })
	r.GET("/tasks/logs", func(c *gin.Context) { emptyArray(c) })
	r.GET("/tasks/logs/latest", func(c *gin.Context) { c.JSON(200, gin.H{}) })
	r.GET("/tasks/next-runs", func(c *gin.Context) { emptyArray(c) })
	
	r.GET("/projects/:id/tasks", func(c *gin.Context) {
		idNum, ok := idParam(c)
		if !ok {
			return
		}
		if !auth.CanAccessProject(c, uint(idNum)) {
			c.JSON(http.StatusForbidden, gin.H{"error": "You do not have access to this project"})
			return
		}
		var tasks []node.ScanTask
		h.db.Where("project_id = ?", idNum).Order("id DESC").Limit(200).Find(&tasks)
		out := make([]gin.H, 0, len(tasks))
		for _, t := range tasks {
			out = append(out, legacyTaskShape(h.db, t))
		}
		c.JSON(http.StatusOK, out)
	})
	
	r.GET("/projects/:id/task-graph", func(c *gin.Context) {
		pidNum, ok := idParam(c)
		if !ok {
			return
		}
		if !auth.CanAccessProject(c, uint(pidNum)) {
			c.JSON(http.StatusForbidden, gin.H{"error": "You do not have access to this project"})
			return
		}
		pid := c.Param("id")
		var tasks []node.ScanTask
		h.db.Where("project_id = ?", pid).Order("id ASC").Limit(200).Find(&tasks)
		type gnode struct {
			ID        string `json:"id"`
			Type      string `json:"type"`
			Label     string `json:"label"`
			TaskID    uint   `json:"task_id,omitempty"`
			AssetID   int64  `json:"asset_id,omitempty"`
			ProjectID *uint  `json:"project_id,omitempty"`
			Alive     bool   `json:"alive,omitempty"`
		}
		type gedge struct {
			Source string `json:"source"`
			Target string `json:"target"`
			Label  string `json:"label,omitempty"`
		}
		nodes := []gnode{}
		edges := []gedge{}
		statusText := map[string]string{"pending": "待执行", "dispatched": "已下发", "running": "运行中", "completed": "已完成", "failed": "失败", "cancelled": "已取消", "paused": "已暂停", "interrupted": "已中断", "retry_wait": "等待重试"}
		if reqLang(c) == "en" {
			statusText = map[string]string{"pending": "pending", "dispatched": "dispatched", "running": "running", "completed": "completed", "failed": "failed", "cancelled": "cancelled", "paused": "paused", "interrupted": "interrupted", "retry_wait": "waiting to retry"}
		}
		taskIDs := []uint{}
		for _, t := range tasks {
			nodes = append(nodes, gnode{ID: fmt.Sprintf("task_%d", t.ID), Type: "task", Label: t.Name + " (" + statusText[t.Status] + ")", TaskID: t.ID, ProjectID: t.ProjectID})
			taskIDs = append(taskIDs, t.ID)
		}
		if len(taskIDs) > 0 {
			var rows []struct {
				AssetID int64
				TaskID  uint
				IP      string
				Domain  string
			}
			h.db.Table("asset_tasks").
				Select("asset_tasks.asset_id AS asset_id, asset_tasks.task_id AS task_id, assets.ip AS ip, assets.domain AS domain").
				Joins("JOIN assets ON assets.id = asset_tasks.asset_id").
				Where("asset_tasks.task_id IN ?", taskIDs).Limit(300).Scan(&rows)
			seen := map[string]bool{}
			hostByIP := map[string]string{}
			for _, r := range rows {
				
				nid, ok := hostByIP[r.IP]
				if !ok {
					nid = fmt.Sprintf("host_%d", r.AssetID)
					hostByIP[r.IP] = nid
				}
				if !seen[nid] {
					seen[nid] = true
					label := r.IP
					if r.Domain != "" {
						label = r.Domain
					}
					nodes = append(nodes, gnode{ID: nid, Type: "host", Label: label, AssetID: r.AssetID, Alive: true})
				}
				edges = append(edges, gedge{Source: fmt.Sprintf("task_%d", r.TaskID), Target: nid})
			}
		}
		c.JSON(http.StatusOK, gin.H{"project_id": pid, "nodes": nodes, "edges": edges})
	})
	
	r.GET("/progress/:id", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "completed", "current": 0, "total": 0, "message": ""})
	})
	
	r.GET("/tasks/:id/assets", func(c *gin.Context) {
		taskIDNum, ok := idParam(c)
		if !ok {
			return
		}
		var taskRow node.ScanTask
		if err := h.db.First(&taskRow, taskIDNum).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "Task not found"})
			return
		}
		if !taskVisible(c, &taskRow) {
			return
		}
		page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
		pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "50"))
		if page < 1 {
			page = 1
		}
		if pageSize <= 0 || pageSize > 200 {
			pageSize = 50
		}
		var total int64
		h.db.Table("assets").
			Joins("JOIN asset_tasks ON asset_tasks.asset_id = assets.id").
			Where("asset_tasks.task_id = ?", taskIDNum).Distinct("assets.id").Count(&total)
		var assets []model.Asset
		h.db.Distinct().
			Joins("JOIN asset_tasks ON asset_tasks.asset_id = assets.id").
			Where("asset_tasks.task_id = ?", taskIDNum).
			Order("assets.id DESC").
			Offset((page - 1) * pageSize).Limit(pageSize).Find(&assets)
		
		c.JSON(http.StatusOK, gin.H{
			"task":      legacyTaskShape(h.db, taskRow),
			"total":     total,
			"page":      page,
			"page_size": pageSize,
			"assets":    assets,
		})
	})
	r.GET("/tasks/scheduler-status", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "stopped", "enabled": false, "scheduler_running": false, "tasks": []any{}})
	})
	r.POST("/tasks/scheduler/start", func(c *gin.Context) { c.JSON(200, gin.H{"status": "stopped"}) })
	r.POST("/tasks/scheduler/stop", func(c *gin.Context) { c.JSON(200, gin.H{"status": "stopped"}) })
	r.GET("/fingerprints", func(c *gin.Context) { emptyArray(c) })
	r.POST("/fingerprints/import", func(c *gin.Context) { c.JSON(200, gin.H{"message": "Feature not enabled"}) })
	r.GET("/agents", func(c *gin.Context) { emptyArray(c) })
	r.GET("/agent/overview", func(c *gin.Context) { c.JSON(200, gin.H{}) })
	r.GET("/agent/project-overview", func(c *gin.Context) { c.JSON(200, gin.H{}) })
	r.GET("/agent/runs", func(c *gin.Context) { emptyArray(c) })
	r.GET("/agent/setting", func(c *gin.Context) { c.JSON(200, gin.H{"enabled": false}) })
	
	NewAIHandler(h.db).RegisterRoutes(r.Group("/ai"))
	r.GET("/api-balances", func(c *gin.Context) { emptyArray(c) })
	r.GET("/asset-groups", func(c *gin.Context) { emptyArray(c) })
	r.GET("/redteam-commands", func(c *gin.Context) { emptyArray(c) })
	r.GET("/system/settings", func(c *gin.Context) { c.JSON(200, gin.H{}) })
	r.POST("/system/settings/feishu/test", func(c *gin.Context) { c.JSON(200, gin.H{"success": false, "message": "Feature not enabled"}) })
}

func emptyList(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"list": []any{}, "total": 0})
}

func emptyArray(c *gin.Context) {
	c.JSON(http.StatusOK, []any{})
}

func legacyTaskShape(db *gorm.DB, t node.ScanTask) gin.H {
	var assetCount int64
	db.Table("asset_tasks").Where("task_id = ?", t.ID).Count(&assetCount)
	return gin.H{
		"asset_count":      assetCount,
		"id":               t.ID,
		"project_id":       t.ProjectID,
		"task_type":        "distributed_scan",
		"name":             t.Name,
		"query_type":       "targets",
		"query_value":      t.Targets,
		"enabled":          t.Status == "running" || t.Status == "dispatched" || t.Status == "pending",
		"interval_minutes": 0,
		"last_run_at":      t.FinishedAt,
		"pages":            0,
		"run_count":        0,
		"status":           t.Status,
		"progress":         t.Progress,
	}
}

func (h *CompatHandler) assetContext(id string) map[string]any {
	var asset model.Asset
	if err := h.db.First(&asset, id).Error; err != nil {
		return map[string]any{}
	}
	m := map[string]any{}
	_ = json.Unmarshal([]byte(asset.Context), &m)
	return m
}

func (h *CompatHandler) assetSnapshots(id string) []gin.H {
	ctx := h.assetContext(id)
	resp, _ := ctx["response"].(string)
	if resp == "" {
		resp, _ = ctx["info"].(string)
	}
	if resp == "" {
		return []gin.H{}
	}
	info, _ := ctx["info"].(string)
	headers := map[string]string{}
	body := info
	if idx := strings.Index(info, "\r\n\r\n"); idx >= 0 {
		for _, line := range strings.Split(info[:idx], "\r\n") {
			if kv := strings.SplitN(line, ":", 2); len(kv) == 2 {
				headers[strings.TrimSpace(kv[0])] = strings.TrimSpace(kv[1])
			}
		}
		body = info[idx:]
	}
	certText := ""
	if raw, ok := ctx["cert"].(string); ok && raw != "" {
		var cert map[string]any
		if json.Unmarshal([]byte(raw), &cert) == nil {
			subject, _ := cert["subject"].(string)
			issuer, _ := cert["issuer"].(string)
			nb, _ := cert["not_before"].(string)
			na, _ := cert["not_after"].(string)
			certText = fmt.Sprintf("Subject: %s\nIssuer: %s\nNot Before: %s UTC\nNot After : %s UTC\nDNS Names: %s\nSignature Algorithm: %s",
				subject, issuer, nb, na, cert["dns_names"], cert["signature_algorithm"])
		}
	}
	return []gin.H{{
		"id":         1,
		"asset_id":   id,
		"created_at": time.Now().Format(time.RFC3339),
		"data": gin.H{
			"service":         gin.H{"response": resp, "cert": certText},
			"headers":         headers,
			"content_preview": body,
		},
	}}
}

func (h *CompatHandler) assetStringList(id string, field string) []gin.H {
	ctx := h.assetContext(id)
	raw, _ := ctx[field].([]any)
	out := []gin.H{}
	i := 0
	for _, item := range raw {
		str, _ := item.(string)
		if str == "" {
			continue
		}
		i++
		row := gin.H{"id": i, "asset_id": id}
		parts := strings.Fields(str)
		switch field {
		case "jsinfo", "urlinfo":
			if len(parts) >= 2 {
				row["url"] = parts[0]
				row["source"] = parts[len(parts)-1]
				row["method"] = "GET"
			} else {
				row["url"] = str
				row["method"] = "GET"
			}
		case "secret":
			row["info_type"] = "sensitive"
			row["value"] = str
		default:
			row["value"] = str
		}
		out = append(out, row)
	}
	return out
}
