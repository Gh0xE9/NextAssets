package v1

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/Gh0xE9/NextAssets/backend/biz/vulnlink"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type VulnHandler struct {
	db *gorm.DB
}

func NewVulnHandler(db *gorm.DB) *VulnHandler {
	return &VulnHandler{db: db}
}

func (h *VulnHandler) RegisterRoutes(r gin.IRouter) {
	r.GET("/vulns", h.List)
	r.GET("/vulns/export", h.Export)
	r.GET("/vulns/:id", h.Get)
}

// VulnRow is one finding as shown in the vulnerability center (and reused
// by the per-asset tab via the same fields).
type VulnRow struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Risk        string     `json:"risk"`
	Status      int8       `json:"status"`
	Service     string     `json:"service,omitempty"`
	AssetID     *int64     `json:"asset_id,omitempty"`
	AssetIP     string     `json:"asset_ip,omitempty"`
	AssetDomain string     `json:"asset_domain,omitempty"`
	AssetPort   int        `json:"asset_port,omitempty"`
	ProjectID   *uint      `json:"project_id,omitempty"`
	ProjectName string     `json:"project_name,omitempty"`
	TaskID      *uint      `json:"task_id,omitempty"`
	TaskName    string     `json:"task_name,omitempty"`
	FirstSeen   *time.Time `json:"first_seen,omitempty"`
}

func (h *VulnHandler) scopedQuery(c *gin.Context) *gorm.DB {
	q := h.db.Table("vuln").
		Select(`vuln.id, vuln.name, vuln.description, vuln.risk, vuln.status,
			vuln_assets.assets_id AS asset_id,
			assets.ip AS asset_ip, assets.domain AS asset_domain, assets.context AS asset_context,
			vt.task_id AS task_id, vt.project_id AS project_id, vt.first_seen AS first_seen,
			scan_tasks.name AS task_name, projects.name AS project_name`).
		Joins("LEFT JOIN vuln_assets ON vuln_assets.vuln_id = vuln.id").
		Joins("LEFT JOIN assets ON assets.id = vuln_assets.assets_id").
		Joins(`LEFT JOIN vuln_tasks vt ON vt.vuln_id = vuln.id AND vt.id = (
			SELECT MIN(vt2.id) FROM vuln_tasks vt2 WHERE vt2.vuln_id = vuln.id
		)`).
		Joins("LEFT JOIN scan_tasks ON scan_tasks.id = vt.task_id").
		Joins("LEFT JOIN projects ON projects.id = vt.project_id")

	if u := auth.Current(c); u != nil && u.Role == auth.RoleProject {
		ids := u.ProjectIDs()
		if len(ids) == 0 {
			return q.Where("1 = 0")
		}
		q = q.Where("EXISTS (SELECT 1 FROM vuln_tasks vx WHERE vx.vuln_id = vuln.id AND vx.project_id IN ?)", ids)
	}
	return q
}

func (h *VulnHandler) applyFilters(c *gin.Context, q *gorm.DB) *gorm.DB {
	if s := strings.TrimSpace(c.Query("q")); s != "" {
		like := "%" + strings.ToLower(s) + "%"
		q = q.Where("LOWER(vuln.name) LIKE ? OR LOWER(vuln.description) LIKE ? OR LOWER(assets.ip) LIKE ? OR LOWER(assets.domain) LIKE ?", like, like, like, like)
	}
	if s := strings.TrimSpace(c.Query("risk")); s != "" {
		q = q.Where("vuln.risk = ?", s)
	}
	if s := strings.TrimSpace(c.Query("status")); s != "" {
		if n, err := strconv.Atoi(s); err == nil {
			q = q.Where("vuln.status = ?", n)
		}
	}
	if s := strings.TrimSpace(c.Query("project_id")); s != "" {
		if n, err := strconv.ParseUint(s, 10, 64); err == nil && n > 0 {
			q = q.Where("EXISTS (SELECT 1 FROM vuln_tasks vx WHERE vx.vuln_id = vuln.id AND vx.project_id = ?)", n)
		}
	}
	if s := strings.TrimSpace(c.Query("task_id")); s != "" {
		if n, err := strconv.ParseUint(s, 10, 64); err == nil && n > 0 {
			q = q.Where("EXISTS (SELECT 1 FROM vuln_tasks vx WHERE vx.vuln_id = vuln.id AND vx.task_id = ?)", n)
		}
	}
	if s := strings.TrimSpace(c.Query("asset_id")); s != "" {
		if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
			q = q.Where("vuln_assets.assets_id = ?", n)
		}
	}
	if s := strings.TrimSpace(c.Query("service")); s != "" {
		like := "%" + strings.ToLower(s) + "%"
		q = q.Where("LOWER(vuln.name) LIKE ? OR LOWER(vuln.description) LIKE ? OR LOWER(assets.context) LIKE ?", like, like, like)
	}
	if s := strings.TrimSpace(c.Query("from")); s != "" {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			q = q.Where("vt.first_seen >= ?", t)
		}
	}
	if s := strings.TrimSpace(c.Query("to")); s != "" {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			q = q.Where("vt.first_seen <= ?", t)
		}
	}
	return q
}

func vulnOrder(c *gin.Context) string {
	sort := strings.ToLower(c.DefaultQuery("sort", "id"))
	order := strings.ToLower(c.DefaultQuery("order", "desc"))
	if order != "asc" {
		order = "desc"
	}
	col := "vuln.id"
	switch sort {
	case "name":
		col = "vuln.name"
	case "risk":
		col = "vuln.risk"
	case "time", "first_seen":
		col = "vt.first_seen"
	case "ip", "asset_ip":
		col = "assets.ip"
	}
	return col + " " + order + ", vuln.id DESC"
}

type rawVulnRow struct {
	ID           int64
	Name         string
	Description  string
	Risk         string
	Status       int8
	AssetID      *int64
	AssetIP      string
	AssetDomain  string
	AssetContext string `gorm:"column:asset_context"`
	ProjectID    *uint
	ProjectName  string
	TaskID       *uint
	TaskName     string
	FirstSeen    *time.Time
}

func toVulnRow(r rawVulnRow) VulnRow {
	port := vulnlink.PortFromContext(r.AssetContext)
	svc := serviceFromContext(r.AssetContext)
	if svc == "" {
		svc = serviceFromText(r.Name, r.Description)
	}
	return VulnRow{
		ID: r.ID, Name: r.Name, Description: r.Description, Risk: r.Risk, Status: r.Status,
		Service: svc, AssetID: r.AssetID, AssetIP: r.AssetIP, AssetDomain: r.AssetDomain, AssetPort: port,
		ProjectID: r.ProjectID, ProjectName: r.ProjectName, TaskID: r.TaskID, TaskName: r.TaskName, FirstSeen: r.FirstSeen,
	}
}

func serviceFromContext(ctx string) string {
	if ctx == "" {
		return ""
	}
	var m map[string]any
	if json.Unmarshal([]byte(ctx), &m) != nil {
		return ""
	}
	if s, ok := m["service"].(string); ok {
		return s
	}
	return ""
}

func serviceFromText(parts ...string) string {
	blob := strings.ToLower(strings.Join(parts, " "))
	for _, s := range []string{"ssh", "rabbitmq", "neo4j", "redis", "mysql", "ftp", "rdp", "smb", "elasticsearch", "mongodb", "postgres", "vnc", "telnet"} {
		if strings.Contains(blob, s) {
			return s
		}
	}
	return ""
}

func (h *VulnHandler) List(c *gin.Context) {
	q := h.applyFilters(c, h.scopedQuery(c))
	var total int64
	if err := q.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list vulnerabilities"})
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 200 {
		size = 20
	}
	var rows []rawVulnRow
	if err := q.Order(vulnOrder(c)).Offset((page - 1) * size).Limit(size).Scan(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list vulnerabilities"})
		return
	}
	list := make([]VulnRow, 0, len(rows))
	for _, r := range rows {
		list = append(list, toVulnRow(r))
	}
	c.JSON(http.StatusOK, gin.H{"list": list, "total": total, "page": page, "page_size": size})
}

func (h *VulnHandler) Get(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ID"})
		return
	}
	q := h.scopedQuery(c).Where("vuln.id = ?", id)
	var rows []rawVulnRow
	if err := q.Scan(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load vulnerability"})
		return
	}
	if len(rows) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Vulnerability not found"})
		return
	}
	out := make([]VulnRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, toVulnRow(r))
	}
	c.JSON(http.StatusOK, gin.H{"item": out[0], "assets": out})
}

func (h *VulnHandler) Export(c *gin.Context) {
	q := h.applyFilters(c, h.scopedQuery(c))
	var rows []rawVulnRow
	if err := q.Order(vulnOrder(c)).Limit(50000).Scan(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to export vulnerabilities"})
		return
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", `attachment; filename="vulns.csv"`)
	w := csv.NewWriter(c.Writer)
	_ = w.Write([]string{"id", "name", "risk", "status", "service", "asset_id", "ip", "domain", "port", "project", "task", "first_seen"})
	for _, r := range rows {
		item := toVulnRow(r)
		seen := ""
		if item.FirstSeen != nil {
			seen = item.FirstSeen.Format(time.RFC3339)
		}
		assetID := ""
		if item.AssetID != nil {
			assetID = strconv.FormatInt(*item.AssetID, 10)
		}
		_ = w.Write([]string{
			strconv.FormatInt(item.ID, 10), item.Name, item.Risk, strconv.Itoa(int(item.Status)), item.Service,
			assetID, item.AssetIP, item.AssetDomain, strconv.Itoa(item.AssetPort),
			item.ProjectName, item.TaskName, seen,
		})
	}
	w.Flush()
}
