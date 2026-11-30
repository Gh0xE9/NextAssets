package v1

import (
	"context"
	"crypto/md5"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz"
	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/Gh0xE9/NextAssets/backend/biz/service"
	data "github.com/Gh0xE9/NextAssets/backend/db"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type AssetHandler struct {
	svc *service.AssetService
	db  *gorm.DB
}

func NewAssetHandler(svc *service.AssetService, db *gorm.DB) *AssetHandler {
	return &AssetHandler{svc: svc, db: db}
}

func (h *AssetHandler) RegisterRoutes(r gin.IRoutes) {
	r.POST("", h.Create)
	r.GET("/stats", h.Stats)
	r.POST("/full_stats", h.FullStats)
	r.GET("/:id", h.Get)
	r.PUT("/:id", h.Update)
	r.DELETE("/:id", h.Delete)
	r.GET("/hash/:hash", h.GetByHash)
	r.GET("/ip/:ip", h.GetByIP)
	r.GET("/domain/:domain", h.GetByDomain)
	r.GET("/status/:status", h.ListByStatus)
	r.POST("/:id/scan", h.Scan)
	r.GET("/domains", h.ListDomains)
	r.GET("/ip/:ip/domains", h.GetDomainsByIP)
	r.GET("/domain/:domain/ips", h.GetIPsByDomain)
	r.POST("/query", h.QueryAssets)
	r.GET("/tags", h.ListTags)
}

func (h *AssetHandler) Create(c *gin.Context) {
	var req struct {
		model.Asset
		ProjectID *uint `json:"project_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	asset := req.Asset
	if asset.Hash == "" {

		asset.Hash = fmt.Sprintf("%x", md5.Sum([]byte(asset.IP+"|"+asset.Domain)))
	}
	if err := h.svc.CreateAsset(&asset); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Create failed"})
		return
	}

	if req.ProjectID != nil && h.db != nil {
		var n int64
		h.db.Model(&node.AssetTask{}).Where("asset_id = ? AND project_id = ?", asset.ID, *req.ProjectID).Count(&n)
		if n == 0 {
			h.db.Create(&node.AssetTask{AssetID: asset.ID, TaskID: 0, ProjectID: req.ProjectID})
		}
	}
	c.JSON(http.StatusOK, asset)
}

func (h *AssetHandler) Get(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	asset, err := h.svc.GetAssetByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Asset not found"})
		return
	}
	c.JSON(http.StatusOK, asset)
}

func (h *AssetHandler) GetByHash(c *gin.Context) {
	hash := c.Param("hash")
	asset, err := h.svc.GetAssetByHash(hash)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Asset not found"})
		return
	}
	c.JSON(http.StatusOK, asset)
}

func (h *AssetHandler) GetByIP(c *gin.Context) {
	ip := c.Param("ip")
	assets, err := h.svc.GetAssetsByIP(ip)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Query failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"total": len(assets), "list": assets})
}

func (h *AssetHandler) GetByDomain(c *gin.Context) {
	domain := c.Param("domain")
	assets, err := h.svc.GetAssetsByDomain(domain)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Query failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"total": len(assets), "list": assets})
}

func (h *AssetHandler) ListByStatus(c *gin.Context) {
	ctx := context.Background()
	redisCli := data.RedisClient()
	statusStr := c.Param("status")
	status, _ := strconv.ParseInt(statusStr, 10, 8)
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "10"))
	offset := (page - 1) * size
	if err := checkPageParam(page, size, offset); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	cacheKey := fmt.Sprintf("assets:status:%d:%d:%d", status, page, size)
	countKey := fmt.Sprintf("assets:status:count:%d", status)
	if page == 1 {
		if val, err := redisCli.Get(ctx, cacheKey).Result(); err == nil {
			var resp map[string]interface{}
			if err := json.Unmarshal([]byte(val), &resp); err == nil {
				c.JSON(200, resp)
				return
			}
		}
	}
	assets, total, err := h.svc.ListAssetsByStatus(int8(status), offset, size)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Query failed"})
		return
	}
	resp := gin.H{"total": total, "list": assets}
	if page == 1 {
		if b, err := json.Marshal(resp); err == nil {
			_ = redisCli.Set(ctx, cacheKey, b, 24*time.Hour).Err()
			_ = redisCli.Set(ctx, countKey, total, 5*time.Minute).Err()
		}
	}
	c.JSON(http.StatusOK, resp)
}

func (h *AssetHandler) Update(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var req model.Asset
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	req.ID = id
	if err := h.svc.UpdateAsset(&req); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Update failed"})
		return
	}
	c.JSON(http.StatusOK, req)
}

func (h *AssetHandler) Delete(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	if err := h.svc.DeleteAsset(id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Delete failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"msg": "Deleted"})
}

func (h *AssetHandler) Scan(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	if err := h.svc.ScanAsset(id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Scan failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"msg": "Scan started"})
}

func (h *AssetHandler) Stats(c *gin.Context) {
	stats, err := h.svc.GetStats()
	if err != nil {
		c.JSON(500, gin.H{"error": "Statistics failed"})
		return
	}
	c.JSON(200, stats)
}

func (h *AssetHandler) FullStats(c *gin.Context) {
	type StatsReq struct {
		Query string `json:"query"`
	}
	var req StatsReq
	_ = c.ShouldBindJSON(&req)
	ctx := context.Background()
	redisCli := data.RedisClient()

	if req.Query != "" {
		cacheKey := fmt.Sprintf("assets:full_stats:%x", md5.Sum([]byte(req.Query)))
		if val, err := redisCli.Get(ctx, cacheKey).Result(); err == nil {
			var stats service.FullStats
			if err := json.Unmarshal([]byte(val), &stats); err == nil {
				c.JSON(200, stats)
				return
			}
		}
		stats, err := h.svc.GetFullStatsWithQuery(req.Query)
		if err != nil {
			c.JSON(500, gin.H{"error": "Statistics failed"})
			return
		}
		if b, err := json.Marshal(stats); err == nil {
			_ = redisCli.Set(ctx, cacheKey, b, 12*time.Hour).Err()
		}
		c.JSON(200, stats)
	} else {

		stats, err := h.svc.GetFullStats()
		if err != nil {
			c.JSON(500, gin.H{"error": "Statistics failed"})
			return
		}
		c.JSON(200, stats)
	}
}

func checkPageParam(page, size, offset int) error {
	if page > 100 || size > 100 {
		return fmt.Errorf("Pagination too large: page<=100, size<=100")
	}
	if offset > 5000 {
		return fmt.Errorf("Offset too large (%d); use cursor pagination (last_id) or narrow the query", offset)
	}
	return nil
}

func (h *AssetHandler) ListDomains(c *gin.Context) {
	query := c.Query("query")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	if size > 1000 {
		size = 1000
	}
	offset := (page - 1) * size

	domains, total, err := h.svc.ListDomainsPaged(query, offset, size)
	if err != nil {
		c.JSON(500, gin.H{"error": "Failed to query domains"})
		return
	}
	c.JSON(200, gin.H{"total": total, "list": domains})
}

func (h *AssetHandler) GetDomainsByIP(c *gin.Context) {
	ctx := context.Background()
	redisCli := data.RedisClient()
	ip := c.Param("ip")
	cacheKey := fmt.Sprintf("domains:byip:%s", ip)
	if val, err := redisCli.Get(ctx, cacheKey).Result(); err == nil {
		var resp map[string]interface{}
		if err := json.Unmarshal([]byte(val), &resp); err == nil {
			c.JSON(200, resp)
			return
		}
	}
	domains, err := h.svc.GetDomainsByIP(ip)
	if err != nil {
		c.JSON(500, gin.H{"error": "Query failed"})
		return
	}
	resp := gin.H{"total": len(domains), "list": domains}
	if b, err := json.Marshal(resp); err == nil {
		_ = redisCli.Set(ctx, cacheKey, b, 24*time.Hour).Err()
	}
	c.JSON(200, resp)
}

func (h *AssetHandler) GetIPsByDomain(c *gin.Context) {
	ctx := context.Background()
	redisCli := data.RedisClient()
	domain := c.Param("domain")
	cacheKey := fmt.Sprintf("ips:bydomain:%s", domain)
	if val, err := redisCli.Get(ctx, cacheKey).Result(); err == nil {
		var resp map[string]interface{}
		if err := json.Unmarshal([]byte(val), &resp); err == nil {
			c.JSON(200, resp)
			return
		}
	}
	ips, err := h.svc.GetIPsByDomain(domain)
	if err != nil {
		c.JSON(500, gin.H{"error": "Query failed"})
		return
	}
	count, err := h.svc.CountIPsByDomain(domain)
	if err != nil {
		c.JSON(500, gin.H{"error": "Statistics failed"})
		return
	}
	resp := gin.H{"total": count, "list": ips}
	if b, err := json.Marshal(resp); err == nil {
		_ = redisCli.Set(ctx, cacheKey, b, 24*time.Hour).Err()
	}
	c.JSON(200, resp)
}

func (h *AssetHandler) ListTags(c *gin.Context) {
	query := c.Query("query")
	if query == "" {

		tags, err := h.svc.GetTags()
		if err != nil {
			c.JSON(500, gin.H{"error": "Failed to load tags"})
			return
		}
		c.JSON(200, gin.H{"tags": tags})
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "10"))
	offset := (page - 1) * size

	assets, total, err := h.svc.GetAssetsByTag(query, offset, size)
	if err != nil {
		c.JSON(500, gin.H{"error": "Query failed"})
		return
	}
	c.JSON(200, gin.H{
		"total": total,
		"list":  assets,
		"tag":   query,
	})
}

func (h *AssetHandler) QueryAssets(c *gin.Context) {
	type QueryReq struct {
		Query  string `json:"query"`
		Page   int    `json:"page"`
		Size   int    `json:"size"`
		LastID int64  `json:"last_id"`
	}
	var req QueryReq
	if err := c.ShouldBindJSON(&req); err != nil {

		req.Query = c.Query("query")
		req.Page, _ = strconv.Atoi(c.DefaultQuery("page", "1"))
		req.Size, _ = strconv.Atoi(c.DefaultQuery("size", "20"))
		lastID, _ := strconv.ParseInt(c.DefaultQuery("last_id", "0"), 10, 64)
		req.LastID = lastID
	}
	if req.Size < 1 {
		req.Size = 20
	}

	if req.LastID > 0 {
		assets, err := h.svc.QueryAssetsSeek(req.Query, req.LastID, req.Size)
		if err != nil {
			c.JSON(500, gin.H{"error": "Query failed"})
			return
		}
		nextLastID := int64(0)
		if len(assets) > 0 {
			nextLastID = assets[len(assets)-1].ID
		}
		c.JSON(200, gin.H{"list": assetsWithSourceTasks(h.db, assets), "next_last_id": nextLastID})
		return
	}

	if req.Page < 1 {
		req.Page = 1
	}
	offset := (req.Page - 1) * req.Size

	if err := checkPageParam(req.Page, req.Size, offset); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	assets, total, err := h.svc.QueryAssets(req.Query, offset, req.Size)
	if err != nil {
		var qe *biz.QueryError
		if errors.As(err, &qe) {
			c.JSON(http.StatusBadRequest, gin.H{"error": qe.Msg})
			return
		}
		log.Printf("[asset] query failed: %v", err)
		c.JSON(500, gin.H{"error": "Query failed"})
		return
	}

	c.JSON(200, gin.H{"total": total, "list": assetsWithSourceTasks(h.db, assets)})
}
