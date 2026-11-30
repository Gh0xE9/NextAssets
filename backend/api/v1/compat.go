package v1

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	data "github.com/Gh0xE9/NextAssets/backend/db"
	"gorm.io/gorm"

	"github.com/gin-gonic/gin"
)

// CompatHandler 兼容层：为前端遗留的 /api/* 接口提供安全兜底。
// 已实现的功能（dashboard/assets/projects/tasks）走真实数据；
// 其余功能模块（指纹库、AI 助手、红队命令等）返回空数据结构，前端页面优雅显示「暂无数据」。
type CompatHandler struct {
	db        *gorm.DB
	dashboard *DashboardHandler
	assets    *AssetHandler
}

func NewCompatHandler(db *gorm.DB, dashboard *DashboardHandler, assets *AssetHandler) *CompatHandler {
	return &CompatHandler{db: db, dashboard: dashboard, assets: assets}
}

func (h *CompatHandler) RegisterRoutes(r gin.IRouter) {
	// 已实现功能的别名
	d := r.Group("/dashboard")
	h.dashboard.RegisterRoutes(d)

	a := r.Group("/assets")
	a.POST("/query", func(c *gin.Context) { c.Request.URL.Path = "/api/v1/assets/query"; h.assets.QueryAssets(c) })
	a.GET("", func(c *gin.Context) {
		// 遗留资产搜索:q 支持简单 DSL(ip="..."、domain="..."、title 含关键词)
		// 以及纯关键词(对 ip/domain/title 模糊匹配)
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
		// 真实统计:支持 project_id / task_id 过滤,资产经 asset_tasks 关联去重
		// 每次 Count 都要全新的查询链(GORM session 复用会污染条件,报 missing FROM-clause)
		buildAsset := func() *gorm.DB {
			q := h.db.Table("assets").Joins("JOIN asset_tasks ON asset_tasks.asset_id = assets.id")
			if ps := c.Query("project_id"); ps != "" {
				q = q.Where("asset_tasks.project_id = ?", ps)
			}
			if ts := c.Query("task_id"); ts != "" {
				q = q.Where("asset_tasks.task_id = ?", ts)
			}
			return q.Distinct()
		}
		buildVuln := func(extra string) *gorm.DB {
			q := h.db.Table("vuln").Joins("JOIN vuln_tasks ON vuln_tasks.vuln_id = vuln.id")
			if ps := c.Query("project_id"); ps != "" {
				q = q.Where("vuln_tasks.project_id = ?", ps)
			}
			if ts := c.Query("task_id"); ts != "" {
				q = q.Where("vuln_tasks.task_id = ?", ts)
			}
			if extra != "" {
				q = q.Where("risk ILIKE ?", "%"+extra+"%")
			}
			return q.Distinct()
		}
		var assetTotal, vulnTotal, high, medium, low, critical int64
		buildAsset().Count(&assetTotal)
		buildVuln("").Count(&vulnTotal)
		buildVuln("危急").Count(&critical)
		buildVuln("高").Count(&high)
		buildVuln("中").Count(&medium)
		buildVuln("低").Count(&low)
		c.JSON(http.StatusOK, gin.H{
			"total":         assetTotal,
			"vulnerability": gin.H{"total": vulnTotal, "critical": critical, "high": high, "medium": medium, "low": low},
		})
	})
	a.GET("/status", func(c *gin.Context) { emptyArray(c) })
	// 有备注的资产列表(分页 + 关键词)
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
	// 资产详情:返回真实资产 + 空的子资源集合(前端子资源面板显示"暂无")
	a.GET("/:id", func(c *gin.Context) {
		id := c.Param("id")
		var asset model.Asset
		if err := h.db.First(&asset, id).Error; err != nil {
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
	// 页面截图:context.screenshot 中的 data URL 解码后输出
	a.GET("/:id/screenshot", func(c *gin.Context) {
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
	// 资产备注
	a.PUT("/:id/note", func(c *gin.Context) {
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
		res := h.db.Model(&model.Asset{}).Where("id = ?", c.Param("id")).UpdateColumn("note", note)
		if res.Error != nil || res.RowsAffected == 0 {
			c.JSON(http.StatusNotFound, gin.H{"error": "Asset not found"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "Note saved", "note": note})
	})
	a.GET("/:id/changes", func(c *gin.Context) {
		var rows []node.AssetChange
		h.db.Where("asset_id = ?", c.Param("id")).Order("id DESC").Limit(200).Find(&rows)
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
	// 以下子资源全部从资产 context JSON 解析(扫描器把响应/证书/JS 信息存入 context)
	a.GET("/:id/snapshots", func(c *gin.Context) { c.JSON(http.StatusOK, h.assetSnapshots(c.Param("id"))) })
	a.GET("/:id/api-endpoints", func(c *gin.Context) { c.JSON(http.StatusOK, h.assetStringList(c.Param("id"), "urlinfo")) })
	a.GET("/:id/js-endpoints", func(c *gin.Context) { c.JSON(http.StatusOK, h.assetStringList(c.Param("id"), "jsinfo")) })
	a.GET("/:id/js-intel", func(c *gin.Context) {
		ctx := h.assetContext(c.Param("id"))
		c.JSON(http.StatusOK, gin.H{"summary": ctx["finger"], "js_files": ctx["urlinfo"]})
	})
	a.GET("/:id/sensitive-infos", func(c *gin.Context) { c.JSON(http.StatusOK, h.assetStringList(c.Param("id"), "secret")) })
	a.GET("/:id/fingerprints", func(c *gin.Context) {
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
	// 被动 Web 检查结果(扫描器上报,入库时拆分到 asset_web_results)
	a.GET("/:id/directory-scans", func(c *gin.Context) { c.JSON(http.StatusOK, node.ListWebResults(h.db, c.Param("id"), "dirscan")) })
	a.GET("/:id/spider-results", func(c *gin.Context) { c.JSON(http.StatusOK, node.ListWebResults(h.db, c.Param("id"), "spider")) })
	a.GET("/:id/cors", func(c *gin.Context) { c.JSON(http.StatusOK, node.ListWebResults(h.db, c.Param("id"), "cors")) })
	a.GET("/:id/js-source-maps", func(c *gin.Context) { c.JSON(http.StatusOK, node.ListWebResults(h.db, c.Param("id"), "sourcemap")) })
	// 删除资产:直接删 assets 行(遗留前端按钮)
	a.DELETE("/:id", func(c *gin.Context) {
		id := c.Param("id")
		var asset model.Asset
		if err := h.db.First(&asset, id).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "Asset not found"})
			return
		}
		h.db.Delete(&asset)
		h.db.Exec("DELETE FROM asset_tasks WHERE asset_id = ?", id)
		h.db.Exec("DELETE FROM asset_web_results WHERE asset_id = ?", id)
		c.JSON(http.StatusOK, gin.H{"message": "Deleted"})
	})
	// 重新扫描:为该资产当前哈希创建一个分布式扫描任务(目标=IP),走既有 NATS 下发链路
	a.POST("/:id/rescan", func(c *gin.Context) {
		id := c.Param("id")
		var asset model.Asset
		if err := h.db.First(&asset, id).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "Asset not found"})
			return
		}
		var online node.ScannerNode
		if err := h.db.Where("status = ?", "online").Order("id ASC").First(&online).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "No scanner node is online; add and start a node on the Nodes page first"})
			return
		}
		var taskID uint
		h.db.Raw("SELECT task_id FROM asset_tasks WHERE asset_id = ? ORDER BY task_id DESC LIMIT 1", id).Scan(&taskID)
		params := map[string]any{
			"ports": "1-10000", "threads": 100, "screenshot": true,
			"timeout_sec": 3600, "engine": "nextassets",
		}
		pj, _ := json.Marshal(params)
		tj, _ := json.Marshal([]string{asset.IP})
		var projectID *uint
		if taskID > 0 {
			var pt node.ScanTask
			if err := h.db.Select("project_id").First(&pt, taskID).Error; err == nil {
				projectID = pt.ProjectID
			}
		}
		task := node.ScanTask{
			Name:      "Asset rescan " + asset.IP,
			NodeID:    &online.ID,
			ProjectID: projectID,
			Engine:    "nextassets",
			Targets:   string(tj),
			Params:    string(pj),
			Status:    "pending",
		}
		if err := h.db.Create(&task).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create the task"})
			return
		}
		if js := data.JS(); js != nil {
			tj2, _ := json.Marshal(gin.H{
				"task_id": task.ID, "node_id": online.ID, "targets": []string{asset.IP},
				"ports": "1-10000", "threads": 100, "screenshot": true,
				"timeout_sec": 3600, "engine": "nextassets",
			})
			ctx2, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if _, err := js.Publish(ctx2, fmt.Sprintf("scan.tasks.%d", online.ID), tj2); err == nil {
				h.db.Model(&task).Update("status", "dispatched")
			}
		}
		c.JSON(http.StatusOK, gin.H{"message": "Rescan task dispatched", "task_id": task.ID})
	})
	a.POST("/batch-screenshot", func(c *gin.Context) { c.JSON(200, gin.H{"message": "Feature not enabled"}) })
	a.POST("/cleanup/orphans", func(c *gin.Context) { c.JSON(200, gin.H{"message": "Feature not enabled"}) })

	// 未实现模块的空数据兜底
	// 真实项目数据(遗留前端形状 {id,name,description,token_usage})
	r.GET("/projects", func(c *gin.Context) {
		type row struct {
			node.Project
			TaskCount int64 `json:"task_count"`
		}
		var projects []node.Project
		h.db.Order("id DESC").Find(&projects)
		out := make([]gin.H, 0, len(projects))
		for _, p := range projects {
			var n int64
			h.db.Model(&node.ScanTask{}).Where("project_id = ?", p.ID).Count(&n)
			out = append(out, gin.H{"id": p.ID, "name": p.Name, "description": p.Description, "token_usage": 0, "task_count": n})
		}
		c.JSON(http.StatusOK, out)
	})
	r.POST("/projects", func(c *gin.Context) { c.JSON(200, gin.H{"message": "Feature not enabled"}) })
	// 真实扫描任务映射为遗留 Task 形状
	r.GET("/tasks", func(c *gin.Context) {
		var tasks []node.ScanTask
		q := h.db.Order("id DESC")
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
	// 项目维度任务列表(遗留形状)
	r.GET("/projects/:id/tasks", func(c *gin.Context) {
		id := c.Param("id")
		var tasks []node.ScanTask
		h.db.Where("project_id = ?", id).Order("id DESC").Limit(200).Find(&tasks)
		out := make([]gin.H, 0, len(tasks))
		for _, t := range tasks {
			out = append(out, legacyTaskShape(h.db, t))
		}
		c.JSON(http.StatusOK, out)
	})
	// 任务执行图:节点=项目内任务+发现的资产,边=任务→资产
	r.GET("/projects/:id/task-graph", func(c *gin.Context) {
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
				// 同一 IP(含多端口资产)只保留一个主机节点,避免图谱重复散点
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
	// 扫描进度查询(当前所有已入库任务均为终态,统一返回 completed)
	r.GET("/progress/:id", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "completed", "current": 0, "total": 0, "message": ""})
	})
	// 任务维度资产(分页,遗留 AssetsResponse 形状)
	r.GET("/tasks/:id/assets", func(c *gin.Context) {
		taskID := c.Param("id")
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
			Where("asset_tasks.task_id = ?", taskID).Distinct().Count(&total)
		var assets []model.Asset
		h.db.Distinct().
			Joins("JOIN asset_tasks ON asset_tasks.asset_id = assets.id").
			Where("asset_tasks.task_id = ?", taskID).
			Order("assets.id DESC").
			Offset((page - 1) * pageSize).Limit(pageSize).Find(&assets)
		// 遗留前端还要 task 对象(展示任务名/类型)
		var taskRow node.ScanTask
		h.db.First(&taskRow, taskID)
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
	// AI 助手:与 /api/v1/ai 同一实现(会话持久化 + SSE 代理)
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

// emptyArray 返回空数组:遗留前端 hooks 对列表接口做 .filter/.map,
// 必须返回数组而不是 {"list":...} 对象,否则整页白屏。
func emptyArray(c *gin.Context) {
	c.JSON(http.StatusOK, []any{})
}

// legacyTaskShape 把 ScanTask 映射为遗留前端 Task 形状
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

// assetContext 读取资产 context JSON 为 map
func (h *CompatHandler) assetContext(id string) map[string]any {
	var asset model.Asset
	if err := h.db.First(&asset, id).Error; err != nil {
		return map[string]any{}
	}
	m := map[string]any{}
	_ = json.Unmarshal([]byte(asset.Context), &m)
	return m
}

// assetSnapshots 从 context 合成快照(响应报文/证书/HTTP 头),供详情页"端口响应/证书详情/HTTP 头"展示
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

// assetStringList 从 context 的字符串数组字段解析子资源行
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
