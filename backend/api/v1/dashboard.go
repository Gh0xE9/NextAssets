package v1

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/service"
	data "github.com/Gh0xE9/NextAssets/backend/db"

	"github.com/gin-gonic/gin"
)

type DashboardHandler struct {
	svc *service.AssetService
}

func NewDashboardHandler(svc *service.AssetService) *DashboardHandler {
	return &DashboardHandler{svc}
}

func (h *DashboardHandler) RegisterRoutes(r gin.IRoutes) {
	r.GET("/overview", h.GetOverview)
	r.GET("/trends", h.GetTrends)
	r.GET("/geographic", h.GetGeographic)
	r.GET("/security", h.GetSecurity)
	r.GET("/realtime", h.GetRealtime)
	r.POST("/cache/clear", h.ClearCache)
}

// ClearCache 清理数据大屏缓存
func (h *DashboardHandler) ClearCache(c *gin.Context) {
	ctx := context.Background()
	redisCli := data.RedisClient()

	// 清理所有数据大屏相关缓存
	cacheKeys := []string{
		"dashboard:overview",
		"dashboard:trends",
		"dashboard:geographic",
		"dashboard:security",
	}

	clearedCount := 0
	for _, key := range cacheKeys {
		if err := redisCli.Del(ctx, key).Err(); err == nil {
			clearedCount++
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"message":      fmt.Sprintf("Cleared %d cache entries", clearedCount),
		"cleared_keys": cacheKeys,
	})
}

// DashboardOverview 数据大屏概览
type DashboardOverview struct {
	TotalAssets    int64 `json:"total_assets"`    // 总资产数
	UniqueIPs      int64 `json:"unique_ips"`      // 唯一IP数
	UniqueDomains  int64 `json:"unique_domains"`  // 唯一域名数
	Countries      int64 `json:"countries"`       // 涉及国家数
	ActiveAssets   int64 `json:"active_assets"`   // 活跃资产数
	InactiveAssets int64 `json:"inactive_assets"` // 非活跃资产数
	TodayAdded     int64 `json:"today_added"`     // 今日新增
	WeekAdded      int64 `json:"week_added"`      // 本周新增
	MonthAdded     int64 `json:"month_added"`     // 本月新增
}

// GetOverview 获取数据大屏概览数据（带缓存）
func (h *DashboardHandler) GetOverview(c *gin.Context) {
	ctx := context.Background()
	redisCli := data.RedisClient()
	cacheKey := "dashboard:overview"

	// 尝试从缓存获取
	if val, err := redisCli.Get(ctx, cacheKey).Result(); err == nil {
		var overview service.DashboardOverview
		if err := json.Unmarshal([]byte(val), &overview); err == nil {
			c.JSON(http.StatusOK, overview)
			return
		}
	}

	// 缓存失效，查询数据库
	overview, err := h.svc.GetDashboardOverview()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load the overview"})
		return
	}

	// 写入缓存，5分钟过期
	if b, err := json.Marshal(overview); err == nil {
		_ = redisCli.Set(ctx, cacheKey, b, 5*time.Minute).Err()
	}

	c.JSON(http.StatusOK, overview)
}

// DashboardTrends 趋势数据
type DashboardTrends struct {
	DailyStats   []DailyStat   `json:"daily_stats"`   // 每日统计
	MonthlyStats []MonthlyStat `json:"monthly_stats"` // 每月统计
	YearlyStats  []YearlyStat  `json:"yearly_stats"`  // 每年统计
}

type DailyStat struct {
	Date  string `json:"date"`
	Count int64  `json:"count"`
}

type MonthlyStat struct {
	Month string `json:"month"`
	Count int64  `json:"count"`
}

type YearlyStat struct {
	Year  string `json:"year"`
	Count int64  `json:"count"`
}

// GetTrends 获取趋势数据（带缓存）
func (h *DashboardHandler) GetTrends(c *gin.Context) {
	ctx := context.Background()
	redisCli := data.RedisClient()
	cacheKey := "dashboard:trends"

	// 尝试从缓存获取
	if val, err := redisCli.Get(ctx, cacheKey).Result(); err == nil {
		var trends service.DashboardTrends
		if err := json.Unmarshal([]byte(val), &trends); err == nil {
			c.JSON(http.StatusOK, trends)
			return
		}
	}

	// 缓存失效，查询数据库
	trends, err := h.svc.GetDashboardTrends()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load trend data"})
		return
	}

	// 写入缓存，10分钟过期
	if b, err := json.Marshal(trends); err == nil {
		_ = redisCli.Set(ctx, cacheKey, b, 10*time.Minute).Err()
	}

	c.JSON(http.StatusOK, trends)
}

// GeographicData 地理分布数据
type GeographicData struct {
	TopCountries []CountryStat  `json:"top_countries"` // 热门国家
	TopProvinces []ProvinceStat `json:"top_provinces"` // 热门省份
	WorldMap     []WorldMapItem `json:"world_map"`     // 世界地图数据
}

type CountryStat struct {
	Country     string `json:"country"`
	CountryCode string `json:"country_code"`
	Count       int64  `json:"count"`
	Icon        string `json:"icon"`
}

type ProvinceStat struct {
	Province string `json:"province"`
	Country  string `json:"country"`
	Count    int64  `json:"count"`
}

type WorldMapItem struct {
	Name  string `json:"name"`
	Value int64  `json:"value"`
	Code  string `json:"code"`
}

// GetGeographic 获取地理分布数据（带缓存）
func (h *DashboardHandler) GetGeographic(c *gin.Context) {
	ctx := context.Background()
	redisCli := data.RedisClient()
	cacheKey := "dashboard:geographic"

	// 尝试从缓存获取
	if val, err := redisCli.Get(ctx, cacheKey).Result(); err == nil {
		var geoData service.GeographicData
		if err := json.Unmarshal([]byte(val), &geoData); err == nil {
			c.JSON(http.StatusOK, geoData)
			return
		}
	}

	// 缓存失效，查询数据库
	geoData, err := h.svc.GetDashboardGeographic()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load geographic data"})
		return
	}

	// 写入缓存，15分钟过期
	if b, err := json.Marshal(geoData); err == nil {
		_ = redisCli.Set(ctx, cacheKey, b, 15*time.Minute).Err()
	}

	c.JSON(http.StatusOK, geoData)
}

// SecurityData 安全相关数据
type SecurityData struct {
	TopPorts        []PortStat      `json:"top_ports"`       // 热门端口
	TopProtocols    []ProtocolStat  `json:"top_protocols"`   // 热门协议
	Components      []ComponentStat `json:"components"`      // 组件统计
	Vulnerabilities []VulnStat      `json:"vulnerabilities"` // 漏洞统计
}

type PortStat struct {
	Port  string `json:"port"`
	Count int64  `json:"count"`
	Risk  string `json:"risk"` // 风险等级
}

type ProtocolStat struct {
	Protocol string `json:"protocol"`
	Count    int64  `json:"count"`
}

type ComponentStat struct {
	Component string `json:"component"`
	Count     int64  `json:"count"`
	Version   string `json:"version"`
}

type VulnStat struct {
	Type  string `json:"type"`
	Count int64  `json:"count"`
	Level string `json:"level"` // 严重程度
}

// GetSecurity 获取安全相关数据（带缓存）
func (h *DashboardHandler) GetSecurity(c *gin.Context) {
	ctx := context.Background()
	redisCli := data.RedisClient()
	cacheKey := "dashboard:security"

	// 尝试从缓存获取
	if val, err := redisCli.Get(ctx, cacheKey).Result(); err == nil {
		var securityData service.SecurityData
		if err := json.Unmarshal([]byte(val), &securityData); err == nil {
			c.JSON(http.StatusOK, securityData)
			return
		}
	}

	// 缓存失效，查询数据库
	securityData, err := h.svc.GetDashboardSecurity()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load security data"})
		return
	}

	// 写入缓存，20分钟过期（安全数据变化较慢）
	if b, err := json.Marshal(securityData); err == nil {
		_ = redisCli.Set(ctx, cacheKey, b, 20*time.Minute).Err()
	}

	c.JSON(http.StatusOK, securityData)
}

// RealtimeData 实时数据
type RealtimeData struct {
	CurrentTime    time.Time  `json:"current_time"`
	OnlineAssets   int64      `json:"online_assets"`
	OfflineAssets  int64      `json:"offline_assets"`
	RecentActivity []Activity `json:"recent_activity"`
}

type Activity struct {
	Time   time.Time `json:"time"`
	Action string    `json:"action"`
	Asset  string    `json:"asset"`
	IP     string    `json:"ip"`
}

// GetRealtime 获取实时数据
func (h *DashboardHandler) GetRealtime(c *gin.Context) {
	// 实时数据不缓存，直接获取
	realtimeData, err := h.svc.GetDashboardRealtime()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load live data"})
		return
	}

	c.JSON(http.StatusOK, realtimeData)
}
