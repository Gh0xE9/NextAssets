package v1

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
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

func (h *DashboardHandler) ClearCache(c *gin.Context) {
	ctx := context.Background()
	redisCli := data.RedisClient()

	cacheKeys := []string{
		"dashboard:overview",
		"dashboard:overview:v2",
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

type DashboardOverview struct {
	TotalAssets    int64 `json:"total_assets"`
	UniqueIPs      int64 `json:"unique_ips"`
	UniqueDomains  int64 `json:"unique_domains"`
	Countries      int64 `json:"countries"`
	ActiveAssets   int64 `json:"active_assets"`
	InactiveAssets int64 `json:"inactive_assets"`
	TodayAdded     int64 `json:"today_added"`
	WeekAdded      int64 `json:"week_added"`
	MonthAdded     int64 `json:"month_added"`
}

func (h *DashboardHandler) GetOverview(c *gin.Context) {
	if ids, ok := auth.ProjectScope(c); ok {
		overview, err := h.svc.GetDashboardOverviewForProjects(ids)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load the overview"})
			return
		}
		c.JSON(http.StatusOK, overview)
		return
	}
	ctx := context.Background()
	redisCli := data.RedisClient()
	cacheKey := "dashboard:overview:v2"

	if val, err := redisCli.Get(ctx, cacheKey).Result(); err == nil {
		var overview service.DashboardOverview
		if err := json.Unmarshal([]byte(val), &overview); err == nil {
			c.JSON(http.StatusOK, overview)
			return
		}
	}

	overview, err := h.svc.GetDashboardOverview()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load the overview"})
		return
	}

	if b, err := json.Marshal(overview); err == nil {
		_ = redisCli.Set(ctx, cacheKey, b, 5*time.Minute).Err()
	}

	c.JSON(http.StatusOK, overview)
}

type DashboardTrends struct {
	DailyStats   []DailyStat   `json:"daily_stats"`
	MonthlyStats []MonthlyStat `json:"monthly_stats"`
	YearlyStats  []YearlyStat  `json:"yearly_stats"`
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

func (h *DashboardHandler) GetTrends(c *gin.Context) {
	ctx := context.Background()
	redisCli := data.RedisClient()
	cacheKey := "dashboard:trends"

	if val, err := redisCli.Get(ctx, cacheKey).Result(); err == nil {
		var trends service.DashboardTrends
		if err := json.Unmarshal([]byte(val), &trends); err == nil {
			c.JSON(http.StatusOK, trends)
			return
		}
	}

	trends, err := h.svc.GetDashboardTrends()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load trend data"})
		return
	}

	if b, err := json.Marshal(trends); err == nil {
		_ = redisCli.Set(ctx, cacheKey, b, 10*time.Minute).Err()
	}

	c.JSON(http.StatusOK, trends)
}

type GeographicData struct {
	TopCountries []CountryStat  `json:"top_countries"`
	TopProvinces []ProvinceStat `json:"top_provinces"`
	WorldMap     []WorldMapItem `json:"world_map"`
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

func (h *DashboardHandler) GetGeographic(c *gin.Context) {
	ctx := context.Background()
	redisCli := data.RedisClient()
	cacheKey := "dashboard:geographic"

	if val, err := redisCli.Get(ctx, cacheKey).Result(); err == nil {
		var geoData service.GeographicData
		if err := json.Unmarshal([]byte(val), &geoData); err == nil {
			c.JSON(http.StatusOK, geoData)
			return
		}
	}

	geoData, err := h.svc.GetDashboardGeographic()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load geographic data"})
		return
	}

	if b, err := json.Marshal(geoData); err == nil {
		_ = redisCli.Set(ctx, cacheKey, b, 15*time.Minute).Err()
	}

	c.JSON(http.StatusOK, geoData)
}

type SecurityData struct {
	TopPorts        []PortStat      `json:"top_ports"`
	TopProtocols    []ProtocolStat  `json:"top_protocols"`
	Components      []ComponentStat `json:"components"`
	Vulnerabilities []VulnStat      `json:"vulnerabilities"`
}

type PortStat struct {
	Port  string `json:"port"`
	Count int64  `json:"count"`
	Risk  string `json:"risk"`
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
	Level string `json:"level"`
}

func (h *DashboardHandler) GetSecurity(c *gin.Context) {
	ctx := context.Background()
	redisCli := data.RedisClient()
	cacheKey := "dashboard:security"

	if val, err := redisCli.Get(ctx, cacheKey).Result(); err == nil {
		var securityData service.SecurityData
		if err := json.Unmarshal([]byte(val), &securityData); err == nil {
			c.JSON(http.StatusOK, securityData)
			return
		}
	}

	securityData, err := h.svc.GetDashboardSecurity()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load security data"})
		return
	}

	if b, err := json.Marshal(securityData); err == nil {
		_ = redisCli.Set(ctx, cacheKey, b, 20*time.Minute).Err()
	}

	c.JSON(http.StatusOK, securityData)
}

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

func (h *DashboardHandler) GetRealtime(c *gin.Context) {

	realtimeData, err := h.svc.GetDashboardRealtime()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load live data"})
		return
	}

	c.JSON(http.StatusOK, realtimeData)
}
