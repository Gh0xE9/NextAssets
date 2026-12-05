package v1

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/Gh0xE9/NextAssets/backend/biz/scanengine"
	"github.com/Gh0xE9/NextAssets/backend/biz/scantpl"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type TemplatesHandler struct{ db *gorm.DB }

func NewTemplatesHandler(db *gorm.DB) *TemplatesHandler { return &TemplatesHandler{db: db} }

func (h *TemplatesHandler) RegisterRoutes(r gin.IRoutes) {
	r.GET("", h.List)
	r.POST("", h.Create)
	r.GET("/:id", h.Get)
	r.PUT("/:id", h.Update)
	r.DELETE("/:id", h.Delete)
}

func (h *TemplatesHandler) List(c *gin.Context) {
	q := h.db.Model(&scantpl.Template{}).Order("builtin DESC, id ASC")
	// Project/readonly users can use builtins and their own saved templates.
	if u := auth.Current(c); u != nil && !u.IsAdmin() {
		q = q.Where("builtin = ? OR owner_user_id = ?", true, u.ID)
	}
	var rows []scantpl.Template
	if err := q.Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list templates"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": rows, "total": len(rows)})
}

func (h *TemplatesHandler) Get(c *gin.Context) {
	t, ok := h.load(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, t)
}

type templateReq struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Engine      string            `json:"engine"`
	Engines     []string          `json:"engines"`
	Ports       string            `json:"ports"`
	Threads     int               `json:"threads"`
	TimeoutSec  int               `json:"timeout_sec"`
	Screenshot  bool              `json:"screenshot"`
	DirScan     bool              `json:"dir_scan"`
	Crawl       bool              `json:"crawl"`
	Brute       bool              `json:"brute"`
	POC         bool              `json:"poc"`
	Slice       bool              `json:"slice"`
	Tags        []string          `json:"tags"`
	FscanOpts   map[string]string `json:"fscan_opts"`
	NodePolicy  string            `json:"node_policy"`
	NodeID      *uint             `json:"node_id"`
}

func (h *TemplatesHandler) Create(c *gin.Context) {
	var req templateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	t, err := req.toTemplate()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if u := auth.Current(c); u != nil {
		id := u.ID
		t.OwnerUserID = &id
	}
	if t.Key == "" {
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		t.Key = "tpl-" + hex.EncodeToString(b)
	}
	if err := h.db.Create(&t).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save the template"})
		return
	}
	c.JSON(http.StatusOK, t)
}

func (h *TemplatesHandler) Update(c *gin.Context) {
	t, ok := h.load(c)
	if !ok {
		return
	}
	if t.Builtin && !auth.IsAdmin(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Built-in templates cannot be edited"})
		return
	}
	if t.OwnerUserID != nil && *t.OwnerUserID != auth.CurrentID(c) && !auth.IsAdmin(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": "You can only edit your own templates"})
		return
	}
	var req templateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	next, err := req.toTemplate()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	next.ID = t.ID
	next.Key = t.Key
	next.Builtin = t.Builtin
	next.OwnerUserID = t.OwnerUserID
	next.CreatedAt = t.CreatedAt
	if err := h.db.Model(t).Select("*").Updates(next).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save the template"})
		return
	}
	h.db.First(t, t.ID)
	c.JSON(http.StatusOK, t)
}

func (h *TemplatesHandler) Delete(c *gin.Context) {
	t, ok := h.load(c)
	if !ok {
		return
	}
	if t.Builtin {
		c.JSON(http.StatusForbidden, gin.H{"error": "Built-in templates cannot be deleted"})
		return
	}
	if t.OwnerUserID != nil && *t.OwnerUserID != auth.CurrentID(c) && !auth.IsAdmin(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": "You can only delete your own templates"})
		return
	}
	if err := h.db.Delete(&scantpl.Template{}, t.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete the template"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Deleted"})
}

func (h *TemplatesHandler) load(c *gin.Context) (*scantpl.Template, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid id"})
		return nil, false
	}
	var t scantpl.Template
	if err := h.db.First(&t, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Template not found"})
		return nil, false
	}
	if t.Builtin {
		return &t, true
	}
	if u := auth.Current(c); u != nil && !u.IsAdmin() && (t.OwnerUserID == nil || *t.OwnerUserID != u.ID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Template not found"})
		return nil, false
	}
	return &t, true
}

func (r templateReq) toTemplate() (scantpl.Template, error) {
	name := strings.TrimSpace(r.Name)
	if name == "" {
		return scantpl.Template{}, errf("Enter a template name")
	}
	engine, _, err := scanengine.Normalize(r.Engine, r.Engines)
	if err != nil {
		return scantpl.Template{}, err
	}
	policy := strings.TrimSpace(r.NodePolicy)
	if policy == "" {
		policy = "auto"
	}
	t := scantpl.Template{
		Name: name, Description: strings.TrimSpace(r.Description), Engine: engine,
		Ports:   strings.ReplaceAll(strings.TrimSpace(r.Ports), " ", ""),
		Threads: r.Threads, TimeoutSec: r.TimeoutSec, Screenshot: r.Screenshot,
		DirScan: r.DirScan, Crawl: r.Crawl, Brute: r.Brute, POC: r.POC, Slice: r.Slice,
		NodePolicy: policy, NodeID: r.NodeID,
	}
	if len(r.Tags) > 0 {
		b, _ := json.Marshal(r.Tags)
		t.Tags = string(b)
	}
	if len(r.FscanOpts) > 0 {
		b, _ := json.Marshal(r.FscanOpts)
		t.FscanOpts = string(b)
	}
	_ = node.TaskParams{} // keep import for future validation hooks
	return t, nil
}

type simpleError string

func (e simpleError) Error() string { return string(e) }
func errf(s string) error           { return simpleError(s) }
