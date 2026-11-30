package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Gh0xE9/NextAssets/backend/biz"
	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	data "github.com/Gh0xE9/NextAssets/backend/db"
	"strings"
	"sync"
	"time"
)

type AssetService struct {
	repo *data.AssetRepo
}

func NewAssetService(repo *data.AssetRepo) *AssetService {
	return &AssetService{repo}
}

func (s *AssetService) CreateAsset(asset *model.Asset) error {
	return s.repo.Create(asset)
}

func (s *AssetService) UpdateAsset(asset *model.Asset) error {
	return s.repo.Update(asset)
}

func (s *AssetService) DeleteAsset(id int64) error {
	return s.repo.Delete(id)
}

func (s *AssetService) GetAssetByID(id int64) (*model.Asset, error) {
	return s.repo.GetByID(id)
}

func (s *AssetService) GetAssetByHash(hash string) (*model.Asset, error) {
	return s.repo.GetByHash(hash)
}

func (s *AssetService) GetAssetsByIP(ip string) ([]model.Asset, error) {
	return s.repo.GetByIP(ip)
}

func (s *AssetService) GetAssetsByDomain(domain string) ([]model.Asset, error) {
	return s.repo.GetByDomain(domain)
}

// 分页参数校验工具
func checkPageParam(page, size, offset int) error {
	if page > 100 || size > 100 {
		return errors.New("Pagination too large: page<=100, size<=100")
	}
	if offset > 5000 {
		return errors.New("offset too large; use cursor pagination")
	}
	return nil
}

func (s *AssetService) ListAssets(offset, limit int) ([]model.Asset, int64, error) {
	if err := checkPageParam(1, limit, offset); err != nil {
		return nil, 0, err
	}
	return s.repo.List(offset, limit)
}

func (s *AssetService) ListAssetsByStatus(status int8, offset, limit int) ([]model.Asset, int64, error) {
	if err := checkPageParam(1, limit, offset); err != nil {
		return nil, 0, err
	}
	return s.repo.ListByStatus(status, offset, limit)
}

func (s *AssetService) ScanAsset(assetID int64) error {
	// 这里调用你的扫描逻辑
	return nil
}

// 统计信息结构体
type AssetStats struct {
	IPCount      int64 `json:"ip_count"`
	CountryCount int64 `json:"country_count"`
	PortCount    int64 `json:"port_count"`
}

// GetStats 统计资产唯一IP、国家、端口数量
func (s *AssetService) GetStats() (*AssetStats, error) {
	var ipCount int64
	var countryCount int64
	var portCount int64
	// 统计唯一IP数量
	if err := s.repo.DB().Model(&model.Asset{}).Distinct("ip").Count(&ipCount).Error; err != nil {
		return nil, err
	}
	// 统计唯一国家数量
	if err := s.repo.DB().Model(&model.Asset{}).Where("country_code != ''").Distinct("country_code").Count(&countryCount).Error; err != nil {
		return nil, err
	}
	// 统计端口数量（假设 context 字段为JSON，key为ports，值为数组或逗号分隔字符串）
	var assets []model.Asset
	if err := s.repo.DB().Select("context").Find(&assets).Error; err != nil {
		return nil, err
	}
	for _, asset := range assets {
		ports := parsePortsFromContext(asset.Context)
		portCount += int64(len(ports))
	}
	return &AssetStats{
		IPCount:      ipCount,
		CountryCount: countryCount,
		PortCount:    portCount,
	}, nil
}

// parsePortsFromContext 解析context中的ports字段，返回端口数组
func parsePortsFromContext(contextStr string) []string {
	// 尝试解析JSON，获取ports字段
	type ctxStruct struct {
		Ports interface{} `json:"ports"`
	}
	var ctx ctxStruct
	var ports []string
	if err := json.Unmarshal([]byte(contextStr), &ctx); err == nil {
		switch v := ctx.Ports.(type) {
		case []interface{}:
			for _, p := range v {
				ports = append(ports, fmt.Sprintf("%v", p))
			}
		case string:
			// 逗号分隔
			for _, p := range strings.Split(v, ",") {
				p = strings.TrimSpace(p)
				if p != "" {
					ports = append(ports, p)
				}
			}
		}
	}
	return ports
}

// FullStats 结构体
type FullStats struct {
	Region    []*biz.RegionNode `json:"region"`
	Year      []biz.YearStat    `json:"year"`
	Port      []biz.NameNumStat `json:"port"`
	Protocol  []biz.NameNumStat `json:"protocol"`
	Component []biz.NameNumStat `json:"component"`
	IP        int64             `json:"ip"`
	Icon      interface{}       `json:"icon"`
	Domain    interface{}       `json:"domain"`
}

type YearStat struct {
	Name string `json:"name"`
	Num  int64  `json:"num"`
}

type NameNumStat struct {
	Name string `json:"name"`
	Num  int64  `json:"num"`
}

// GetFullStats 返回完整统计
func (s *AssetService) GetFullStats() (*FullStats, error) {
	ctx := context.Background()
	redisCli := data.RedisClient()
	cacheKey := "assets:full_stats"
	if val, err := redisCli.Get(ctx, cacheKey).Result(); err == nil {
		var stats FullStats
		if err := json.Unmarshal([]byte(val), &stats); err == nil {
			return &stats, nil
		}
	}
	// 缓存失效，异步刷新
	go func() {
		_ = s.refreshFullStats()
	}()
	return nil, errors.New("Statistics are refreshing; try again shortly")
}

// 真正查库并写缓存
func (s *AssetService) refreshFullStats() error {
	start := time.Now()
	region, err := s.GetGeoStats()
	if err != nil {
		fmt.Printf("[FullStats] region stats failed: %v\n", err)
		return err
	}
	var yearRows []struct {
		Year string
		Num  int64
	}
	err = s.repo.DB().Model(&model.Asset{}).
		Select("TO_CHAR(create_time, 'YYYY') as year, COUNT(*) as num").
		Group("year").
		Order("year DESC").
		Scan(&yearRows).Error
	if err != nil {
		fmt.Printf("[FullStats] year stats failed: %v\n", err)
		return err
	}
	var years []biz.YearStat
	for _, y := range yearRows {
		years = append(years, biz.YearStat{Name: y.Year, Num: y.Num})
	}
	// 只查近一年数据，分批处理 context 字段
	oneYearAgo := time.Now().AddDate(-1, 0, 0)
	db := s.repo.DB().Where("create_time >= ?", oneYearAgo)
	batchSize := 10000
	offset := 0
	portMap := map[string]int64{}
	protocolMap := map[string]int64{}
	componentMap := map[string]int64{}
	skipCount := 0
	for {
		var assets []model.Asset
		err := db.Select("context").Order("id").Offset(offset).Limit(batchSize).Find(&assets).Error
		if err != nil {
			fmt.Printf("[FullStats] context batch query failed: %v\n", err)
			break
		}
		if len(assets) == 0 {
			break
		}
		for _, asset := range assets {
			func() {
				defer func() {
					if r := recover(); r != nil {
						skipCount++
						fmt.Printf("[FullStats] context parse panic: %v, context=%s\n", r, asset.Context)
					}
				}()
				for _, p := range parseFieldFromContext(asset.Context, "ports") {
					portMap[p]++
				}
				for _, p := range parseFieldFromContext(asset.Context, "protocol") {
					protocolMap[p]++
				}
				for _, c := range parseFieldFromContext(asset.Context, "component") {
					componentMap[c]++
				}
			}()
		}
		offset += batchSize
	}
	if skipCount > 0 {
		fmt.Printf("[FullStats] context rows skipped: %d\n", skipCount)
	}
	var ports, protocols, components []biz.NameNumStat
	for k, v := range portMap {
		ports = append(ports, biz.NameNumStat{Name: k, Num: v})
	}
	for k, v := range protocolMap {
		protocols = append(protocols, biz.NameNumStat{Name: k, Num: v})
	}
	for k, v := range componentMap {
		components = append(components, biz.NameNumStat{Name: k, Num: v})
	}
	var ipCount int64
	if err := s.repo.DB().Model(&model.Asset{}).Distinct("ip").Count(&ipCount).Error; err != nil {
		fmt.Printf("[FullStats] ip stats failed: %v\n", err)
		return err
	}
	stats := FullStats{
		Region:    region,
		Year:      years,
		Port:      ports,
		Protocol:  protocols,
		Component: components,
		IP:        ipCount,
	}
	b, err := json.Marshal(stats)
	if err != nil {
		fmt.Printf("[FullStats] failed to serialize result: %v\n", err)
		return err
	}
	redisCli := data.RedisClient()
	if err := redisCli.Set(context.Background(), "assets:full_stats", b, 24*time.Hour).Err(); err != nil {
		fmt.Printf("[FullStats] Redis write failed: %v\n", err)
	}
	cost := time.Since(start)
	fmt.Printf("[FullStats] done in %v, skipped: %d\n", cost, skipCount)
	// 结果为空兜底
	if len(region) == 0 && len(years) == 0 && len(ports) == 0 && len(protocols) == 0 && len(components) == 0 && ipCount == 0 {
		fmt.Printf("[FullStats] empty result; returning an empty structure\n")
	}
	return nil
}

// parseFieldFromContext 解析context中的某个字段，返回字符串数组
func parseFieldFromContext(contextStr, field string) []string {
	var result []string
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(contextStr), &m); err == nil {
		if v, ok := m[field]; ok {
			switch vv := v.(type) {
			case []interface{}:
				for _, p := range vv {
					result = append(result, fmt.Sprintf("%v", p))
				}
			case string:
				for _, p := range strings.Split(vv, ",") {
					p = strings.TrimSpace(p)
					if p != "" {
						result = append(result, p)
					}
				}
			}
		}
	}
	return result
}

// 区域树结构体
type RegionNode struct {
	Id       string        `json:"id"`
	Name     string        `json:"name"`
	Num      int           `json:"num"`
	Icon     string        `json:"icon"`
	Children []*RegionNode `json:"children"`
}

// GetGeoStats 返回国家-省份分布树（每个IP只算一个国家，去重）
func (s *AssetService) GetGeoStats() ([]*biz.RegionNode, error) {
	// 使用子查询优化 + 覆盖索引
	type GeoResult struct {
		IP          string
		Country     string
		Province    string
		CountryIcon string
	}

	var results []GeoResult

	// 优化后的SQL查询 - 使用子查询避免大结果集
	err := s.repo.DB().Raw(`
		SELECT 
			a.ip, 
			COALESCE(a.country, '未知') AS country,
			a.province,
			a.country_icon
		FROM assets a
		JOIN (
			SELECT ip, MAX(id) AS max_id
			FROM assets
			GROUP BY ip
		) AS latest ON a.id = latest.max_id
	`).Scan(&results).Error

	if err != nil {
		return nil, err
	}

	// 内存中聚合处理
	countryMap := make(map[string]*biz.RegionNode)
	provinceMap := make(map[string]map[string]int) // country -> province -> count

	// 第一遍：统计国家和省份计数
	for _, r := range results {
		country := r.Country
		if country == "" {
			country = "未知"
		}

		// 统计国家计数
		if _, ok := countryMap[country]; !ok {
			countryMap[country] = &biz.RegionNode{
				Id:       country,
				Name:     country,
				Icon:     r.CountryIcon,
				Num:      0,
				Children: []*biz.RegionNode{},
			}
		}
		countryMap[country].Num++

		// 统计省份计数
		if r.Province != "" {
			if _, ok := provinceMap[country]; !ok {
				provinceMap[country] = make(map[string]int)
			}
			provinceMap[country][r.Province]++
		}
	}

	// 第二遍：构建省份节点
	for country, provinces := range provinceMap {
		node, ok := countryMap[country]
		if !ok {
			continue
		}

		// 预分配足够空间
		node.Children = make([]*biz.RegionNode, 0, len(provinces))

		for province, count := range provinces {
			node.Children = append(node.Children, &biz.RegionNode{
				Id:       country + "___" + province,
				Name:     province,
				Num:      count,
				Icon:     "",
				Children: []*biz.RegionNode{},
			})
		}
	}

	// 转换为列表
	regionList := make([]*biz.RegionNode, 0, len(countryMap))
	for _, v := range countryMap {
		regionList = append(regionList, v)
	}

	return regionList, nil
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
	// 分布式模块统计(项目/任务/指纹/红队命令,前端首页卡片)
	TotalProjects        int64             `json:"total_projects"`
	TotalTasks           int64             `json:"total_tasks"`
	TotalFingerprints    int64             `json:"total_fingerprints"`
	TotalRedteamCommands int64             `json:"total_redteam_commands"` // 兼容旧前端:与 total_vulns 相同
	TotalVulns           int64             `json:"total_vulns"`
	ProjectStats         []ProjectStatItem `json:"project_stats"`
	TopTasks             []TaskStatItem    `json:"top_tasks"`
}

// ProjectStatItem 项目资产分布(字段名与前端 HomePage 契约一致)
type ProjectStatItem struct {
	ProjectID   uint   `json:"project_id"`
	ProjectName string `json:"project_name"`
	AssetCount  int64  `json:"asset_count"`
	TaskCount   int64  `json:"task_count"`
	TokenUsage  int64  `json:"token_usage"`
}

// TaskStatItem 任务资产 Top
type TaskStatItem struct {
	TaskID     uint   `json:"task_id"`
	TaskName   string `json:"task_name"`
	AssetCount int64  `json:"asset_count"`
	TokenUsage int64  `json:"token_usage"`
}

// GetDashboardOverview 获取数据大屏概览数据
func (s *AssetService) GetDashboardOverview() (*DashboardOverview, error) {
	var overview DashboardOverview

	// 设置查询超时
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	// 使用并行查询提升性能
	var wg sync.WaitGroup
	errChan := make(chan error, 8)

	// 总资产数 - 使用覆盖索引优化
	wg.Add(1)
	go func() {
		defer wg.Done()
		// 使用估算查询，避免全表扫描
		err := s.repo.DB().WithContext(ctx).Raw(`
			SELECT reltuples::bigint AS total_assets
			FROM pg_class
			WHERE relname = 'assets'
		`).Scan(&overview.TotalAssets).Error
		// 估算失败、为 -1(从未 ANALYZE)或表较小(估算不准)时,回退到 COUNT 精确查询
		if err != nil || overview.TotalAssets < 200000 {
			if err := s.repo.DB().WithContext(ctx).Model(&model.Asset{}).Count(&overview.TotalAssets).Error; err != nil {
				errChan <- fmt.Errorf("failed to count assets: %w", err)
			}
		}
	}()

	// 唯一IP数 - 使用估算查询
	wg.Add(1)
	go func() {
		defer wg.Done()
		// 使用估算查询，避免COUNT(DISTINCT)
		err := s.repo.DB().WithContext(ctx).Raw(`
			SELECT COUNT(*) as unique_ips
				FROM (
					SELECT 1 FROM assets
					WHERE ip != ''
				GROUP BY ip
				LIMIT 100000
			) AS unique_ips
		`).Scan(&overview.UniqueIPs).Error
		if err != nil {
			errChan <- fmt.Errorf("failed to count unique IPs: %w", err)
		}
	}()

	// 唯一域名数 - 使用估算查询
	wg.Add(1)
	go func() {
		defer wg.Done()
		err := s.repo.DB().WithContext(ctx).Raw(`
			SELECT COUNT(*) as unique_domains
				FROM (
					SELECT 1 FROM assets
					WHERE domain != ''
				GROUP BY domain
				LIMIT 100000
			) AS unique_domains
		`).Scan(&overview.UniqueDomains).Error
		if err != nil {
			errChan <- fmt.Errorf("failed to count unique domains: %w", err)
		}
	}()

	// 涉及国家数 - 使用估算查询
	wg.Add(1)
	go func() {
		defer wg.Done()
		err := s.repo.DB().WithContext(ctx).Raw(`
			SELECT COUNT(*) as countries
				FROM (
					SELECT 1 FROM assets
					WHERE country_code != ''
				GROUP BY country_code
				LIMIT 1000
			) AS unique_countries
		`).Scan(&overview.Countries).Error
		if err != nil {
			errChan <- fmt.Errorf("failed to count countries: %w", err)
		}
	}()

	// 活跃资产数（status = 1）- 使用覆盖索引
	wg.Add(1)
	go func() {
		defer wg.Done()
		err := s.repo.DB().WithContext(ctx).Raw(`
			SELECT COUNT(*) as active_assets
			FROM assets
			WHERE status = 1
		`).Scan(&overview.ActiveAssets).Error
		if err != nil {
			errChan <- fmt.Errorf("failed to count active assets: %w", err)
		}
	}()

	// 非活跃资产数（status != 1）
	wg.Add(1)
	go func() {
		defer wg.Done()
		err := s.repo.DB().WithContext(ctx).Raw(`
			SELECT COUNT(*) as inactive_assets
			FROM assets
			WHERE status != 1
		`).Scan(&overview.InactiveAssets).Error
		if err != nil {
			errChan <- fmt.Errorf("failed to count inactive assets: %w", err)
		}
	}()

	// 今日新增 - 使用日期索引优化
	wg.Add(1)
	go func() {
		defer wg.Done()
		now := time.Now()
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		err := s.repo.DB().WithContext(ctx).Raw(`
			SELECT COUNT(*) as today_added
			FROM assets
			WHERE create_time >= ?
		`, today).Scan(&overview.TodayAdded).Error
		if err != nil {
			errChan <- fmt.Errorf("failed to count today's new assets: %w", err)
		}
	}()

	// 本周新增 - 使用日期索引优化
	wg.Add(1)
	go func() {
		defer wg.Done()
		now := time.Now()
		weekStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -int(now.Weekday()))
		err := s.repo.DB().WithContext(ctx).Raw(`
			SELECT COUNT(*) as week_added
			FROM assets
			WHERE create_time >= ?
		`, weekStart).Scan(&overview.WeekAdded).Error
		if err != nil {
			errChan <- fmt.Errorf("failed to count this week's new assets: %w", err)
		}
	}()

	// 本月新增 - 使用日期索引优化
	wg.Add(1)
	go func() {
		defer wg.Done()
		now := time.Now()
		monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		err := s.repo.DB().WithContext(ctx).Raw(`
			SELECT COUNT(*) as month_added
			FROM assets
			WHERE create_time >= ?
		`, monthStart).Scan(&overview.MonthAdded).Error
		if err != nil {
			errChan <- fmt.Errorf("failed to count this month's new assets: %w", err)
		}
	}()

	// 等待所有查询完成
	wg.Wait()
	close(errChan)

	// 检查是否有错误
	for err := range errChan {
		return nil, err
	}

	// 分布式模块统计:项目数/任务数/指纹/红队命令 + 项目资产分布 + 任务资产 Top
	var totalProjects, totalTasks, totalFingerprints, totalRedteam int64
	s.repo.DB().Table("projects").Count(&totalProjects)
	s.repo.DB().Table("scan_tasks").Count(&totalTasks)
	// 指纹:已识别出指纹/组件的资产数(扫描节点写入 context.finger)
	s.repo.DB().Table("assets").Where(`context LIKE '%"finger":"_%'`).Count(&totalFingerprints)
	s.repo.DB().Table("vuln").Count(&totalRedteam)
	overview.TotalProjects = totalProjects
	overview.TotalTasks = totalTasks
	overview.TotalFingerprints = totalFingerprints
	overview.TotalRedteamCommands = totalRedteam
	overview.TotalVulns = totalRedteam

	// 项目资产分布(每项目去重资产数)
	var projRows []struct {
		ID    uint
		Name  string
		Count int64
	}
	s.repo.DB().Table("projects").
		Select("projects.id AS id, projects.name AS name, COUNT(DISTINCT asset_tasks.asset_id) AS count").
		Joins("LEFT JOIN asset_tasks ON asset_tasks.project_id = projects.id").
		Group("projects.id, projects.name").
		Order("count DESC").Limit(8).Scan(&projRows)
	for _, r := range projRows {
		overview.ProjectStats = append(overview.ProjectStats, ProjectStatItem{ProjectID: r.ID, ProjectName: r.Name, AssetCount: r.Count})
	}

	// 任务资产 Top(每任务去重资产数)
	var taskRows []struct {
		ID    uint
		Name  string
		Count int64
	}
	s.repo.DB().Table("scan_tasks").
		Select("scan_tasks.id AS id, scan_tasks.name AS name, COUNT(DISTINCT asset_tasks.asset_id) AS count").
		Joins("LEFT JOIN asset_tasks ON asset_tasks.task_id = scan_tasks.id").
		Group("scan_tasks.id, scan_tasks.name").
		Order("count DESC").Limit(8).Scan(&taskRows)
	for _, r := range taskRows {
		overview.TopTasks = append(overview.TopTasks, TaskStatItem{TaskID: r.ID, TaskName: r.Name, AssetCount: r.Count})
	}

	return &overview, nil
}

// DashboardTrends 趋势数据
type DashboardTrends struct {
	DailyStats   []biz.DailyStat   `json:"daily_stats"`   // 每日统计
	MonthlyStats []biz.MonthlyStat `json:"monthly_stats"` // 每月统计
	YearlyStats  []biz.YearlyStat  `json:"yearly_stats"`  // 每年统计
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

// GetDashboardTrends 获取趋势数据
func (s *AssetService) GetDashboardTrends() (*DashboardTrends, error) {
	var trends DashboardTrends

	// 设置查询超时
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// 使用并行查询提升性能
	var wg sync.WaitGroup
	errChan := make(chan error, 3)

	// 最近30天的每日统计 - 使用日期索引优化
	wg.Add(1)
	go func() {
		defer wg.Done()
		var dailyRows []struct {
			Date  string
			Count int64
		}
		// 使用日期索引优化，限制查询范围
		err := s.repo.DB().WithContext(ctx).Raw(`
			SELECT create_time::date::text as date, COUNT(*) as count
			FROM assets
			WHERE create_time >= CURRENT_DATE - INTERVAL '30 days'
			GROUP BY create_time::date
			ORDER BY create_time::date
		`).Scan(&dailyRows).Error
		if err != nil {
			errChan <- fmt.Errorf("failed to compute the daily trend: %w", err)
			return
		}

		for _, row := range dailyRows {
			trends.DailyStats = append(trends.DailyStats, biz.DailyStat{
				Date:  row.Date,
				Count: row.Count,
			})
		}
	}()

	// 最近12个月的每月统计 - 使用日期索引优化
	wg.Add(1)
	go func() {
		defer wg.Done()
		var monthlyRows []struct {
			Month string
			Count int64
		}
		err := s.repo.DB().WithContext(ctx).Raw(`
			SELECT TO_CHAR(create_time, 'YYYY-MM') as month, COUNT(*) as count
			FROM assets
			WHERE create_time >= CURRENT_DATE - INTERVAL '12 months'
			GROUP BY TO_CHAR(create_time, 'YYYY-MM')
			ORDER BY month
		`).Scan(&monthlyRows).Error
		if err != nil {
			errChan <- fmt.Errorf("failed to compute the monthly trend: %w", err)
			return
		}

		for _, row := range monthlyRows {
			trends.MonthlyStats = append(trends.MonthlyStats, biz.MonthlyStat{
				Month: row.Month,
				Count: row.Count,
			})
		}
	}()

	// 每年的统计 - 使用日期索引优化
	wg.Add(1)
	go func() {
		defer wg.Done()
		var yearlyRows []struct {
			Year  string
			Count int64
		}
		err := s.repo.DB().WithContext(ctx).Raw(`
			SELECT TO_CHAR(create_time, 'YYYY') as year, COUNT(*) as count
			FROM assets
			GROUP BY TO_CHAR(create_time, 'YYYY')
			ORDER BY year
		`).Scan(&yearlyRows).Error
		if err != nil {
			errChan <- fmt.Errorf("failed to compute the yearly trend: %w", err)
			return
		}

		for _, row := range yearlyRows {
			trends.YearlyStats = append(trends.YearlyStats, biz.YearlyStat{
				Year:  row.Year,
				Count: row.Count,
			})
		}
	}()

	// 等待所有查询完成
	wg.Wait()
	close(errChan)

	// 检查是否有错误
	for err := range errChan {
		return nil, err
	}

	return &trends, nil
}

// GeographicData 地理分布数据
type GeographicData struct {
	TopCountries []biz.CountryStat  `json:"top_countries"` // 热门国家
	TopProvinces []biz.ProvinceStat `json:"top_provinces"` // 热门省份
	WorldMap     []biz.WorldMapItem `json:"world_map"`     // 世界地图数据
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

// GetDashboardGeographic 获取地理分布数据
func (s *AssetService) GetDashboardGeographic() (*GeographicData, error) {
	var geoData GeographicData

	// 设置查询超时
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// 使用并行查询提升性能
	var wg sync.WaitGroup
	errChan := make(chan error, 3)

	// 热门国家（前10）- 使用窗口函数优化
	wg.Add(1)
	go func() {
		defer wg.Done()
		var countryRows []struct {
			Country     string
			CountryCode string
			Count       int64
			Icon        string
		}
		// 使用窗口函数和子查询优化，避免全表扫描
		err := s.repo.DB().WithContext(ctx).Raw(`
			SELECT 
				country, 
				country_code, 
				COUNT(*) as count, 
				country_icon as icon
				FROM (
					SELECT DISTINCT ip, country, country_code, country_icon
					FROM assets
					WHERE country != '' AND ip != '' AND country_code != ''
				LIMIT 50000
			) a
			GROUP BY country, country_code, country_icon
			ORDER BY count DESC 
			LIMIT 10
		`).Scan(&countryRows).Error
		if err != nil {
			errChan <- fmt.Errorf("failed to compute top countries: %w", err)
			return
		}

		for _, row := range countryRows {
			geoData.TopCountries = append(geoData.TopCountries, biz.CountryStat{
				Country:     row.Country,
				CountryCode: row.CountryCode,
				Count:       row.Count,
				Icon:        row.Icon,
			})
		}
	}()

	// 热门省份（前10）- 使用索引优化
	wg.Add(1)
	go func() {
		defer wg.Done()
		var provinceRows []struct {
			Province string
			Country  string
			Count    int64
		}
		err := s.repo.DB().WithContext(ctx).Raw(`
			SELECT 
				province, 
				country, 
				COUNT(*) as count
				FROM (
					SELECT DISTINCT ip, province, country
					FROM assets
					WHERE province != '' AND ip != '' AND country != ''
				LIMIT 50000
			) a
			GROUP BY province, country
			ORDER BY count DESC 
			LIMIT 10
		`).Scan(&provinceRows).Error
		if err != nil {
			errChan <- fmt.Errorf("failed to compute top provinces: %w", err)
			return
		}

		for _, row := range provinceRows {
			geoData.TopProvinces = append(geoData.TopProvinces, biz.ProvinceStat{
				Province: row.Province,
				Country:  row.Country,
				Count:    row.Count,
			})
		}
	}()

	// 世界地图数据 - 使用索引优化
	wg.Add(1)
	go func() {
		defer wg.Done()
		var worldMapRows []struct {
			Country     string
			CountryCode string
			Count       int64
		}
		err := s.repo.DB().WithContext(ctx).Raw(`
			SELECT 
				country, 
				country_code, 
				COUNT(*) as count
				FROM (
					SELECT DISTINCT ip, country, country_code
					FROM assets
					WHERE country != '' AND country_code != '' AND ip != ''
				LIMIT 50000
			) a
			GROUP BY country, country_code
			ORDER BY count DESC
		`).Scan(&worldMapRows).Error
		if err != nil {
			errChan <- fmt.Errorf("failed to compute world map data: %w", err)
			return
		}

		for _, row := range worldMapRows {
			geoData.WorldMap = append(geoData.WorldMap, biz.WorldMapItem{
				Name:  row.Country,
				Value: row.Count,
				Code:  row.CountryCode,
			})
		}
	}()

	// 等待所有查询完成
	wg.Wait()
	close(errChan)

	// 检查是否有错误
	for err := range errChan {
		return nil, err
	}

	return &geoData, nil
}

// SecurityData 安全相关数据
type SecurityData struct {
	TopPorts        []biz.PortStat      `json:"top_ports"`       // 热门端口
	TopProtocols    []biz.ProtocolStat  `json:"top_protocols"`   // 热门协议
	Components      []biz.ComponentStat `json:"components"`      // 组件统计
	Vulnerabilities []biz.VulnStat      `json:"vulnerabilities"` // 漏洞统计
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

// GetDashboardSecurity 获取安全相关数据
func (s *AssetService) GetDashboardSecurity() (*SecurityData, error) {
	var securityData SecurityData

	// 设置查询超时
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	// 使用并行查询提升性能
	var wg sync.WaitGroup
	errChan := make(chan error, 4)

	// 端口统计 - 使用JSON函数优化
	wg.Add(1)
	go func() {
		defer wg.Done()
		var portRows []struct {
			Port  string
			Count int64
		}
		// 使用JSON函数直接查询，避免解析所有context
		err := s.repo.DB().WithContext(ctx).Raw(`
			SELECT
				context::jsonb->'ports'->>0 as port,
				COUNT(*) as count
			FROM assets
			WHERE context IS NOT NULL
				AND context::jsonb->'ports' IS NOT NULL
				AND context::jsonb->'ports' != '[]'::jsonb
			GROUP BY port
			ORDER BY count DESC
			LIMIT 20
		`).Scan(&portRows).Error
		if err != nil {
			errChan <- fmt.Errorf("failed to compute port stats: %w", err)
			return
		}

		for _, row := range portRows {
			if row.Port != "" {
				securityData.TopPorts = append(securityData.TopPorts, biz.PortStat{
					Port:  row.Port,
					Count: row.Count,
					Risk:  getPortRisk(row.Port),
				})
			}
		}
	}()

	// 协议统计 - 使用JSON函数优化
	wg.Add(1)
	go func() {
		defer wg.Done()
		var protocolRows []struct {
			Protocol string
			Count    int64
		}
		err := s.repo.DB().WithContext(ctx).Raw(`
			SELECT
				context::jsonb->'protocol'->>0 as protocol,
				COUNT(*) as count
			FROM assets
			WHERE context IS NOT NULL
				AND context::jsonb->'protocol' IS NOT NULL
				AND context::jsonb->'protocol' != '[]'::jsonb
			GROUP BY protocol
			ORDER BY count DESC
			LIMIT 20
		`).Scan(&protocolRows).Error
		if err != nil {
			errChan <- fmt.Errorf("failed to compute protocol stats: %w", err)
			return
		}

		for _, row := range protocolRows {
			if row.Protocol != "" {
				securityData.TopProtocols = append(securityData.TopProtocols, biz.ProtocolStat{
					Protocol: row.Protocol,
					Count:    row.Count,
				})
			}
		}
	}()

	// 组件统计 - 使用JSON函数优化
	wg.Add(1)
	go func() {
		defer wg.Done()
		var componentRows []struct {
			Component string
			Count     int64
		}
		err := s.repo.DB().WithContext(ctx).Raw(`
			SELECT
				context::jsonb->'component'->>0 as component,
				COUNT(*) as count
			FROM assets
			WHERE context IS NOT NULL
				AND context::jsonb->'component' IS NOT NULL
				AND context::jsonb->'component' != '[]'::jsonb
			GROUP BY component
			ORDER BY count DESC
			LIMIT 20
		`).Scan(&componentRows).Error
		if err != nil {
			errChan <- fmt.Errorf("failed to compute component stats: %w", err)
			return
		}

		for _, row := range componentRows {
			if row.Component != "" {
				securityData.Components = append(securityData.Components, biz.ComponentStat{
					Component: row.Component,
					Count:     row.Count,
					Version:   "", // 版本信息需要额外解析
				})
			}
		}
	}()

	// 漏洞统计 - 使用JSON函数优化
	wg.Add(1)
	go func() {
		defer wg.Done()
		var vulnRows []struct {
			Type  string
			Count int64
		}
		err := s.repo.DB().WithContext(ctx).Raw(`
			SELECT
				context::jsonb->'vulnerabilities'->0->>'type' as type,
				COUNT(*) as count
			FROM assets
			WHERE context IS NOT NULL
				AND context::jsonb->'vulnerabilities' IS NOT NULL
				AND context::jsonb->'vulnerabilities' != '[]'::jsonb
			GROUP BY type
			ORDER BY count DESC
			LIMIT 20
		`).Scan(&vulnRows).Error
		if err != nil {
			errChan <- fmt.Errorf("failed to compute vulnerability stats: %w", err)
			return
		}

		for _, row := range vulnRows {
			if row.Type != "" {
				securityData.Vulnerabilities = append(securityData.Vulnerabilities, biz.VulnStat{
					Type:  row.Type,
					Count: row.Count,
					Level: "未知", // 严重程度需要额外解析
				})
			}
		}
	}()

	// 等待所有查询完成
	wg.Wait()
	close(errChan)

	// 检查是否有错误
	for err := range errChan {
		return nil, err
	}

	return &securityData, nil
}

// RealtimeData 实时数据
type RealtimeData struct {
	CurrentTime    time.Time      `json:"current_time"`
	OnlineAssets   int64          `json:"online_assets"`
	OfflineAssets  int64          `json:"offline_assets"`
	RecentActivity []biz.Activity `json:"recent_activity"`
}

// GetDashboardRealtime 获取实时数据
func (s *AssetService) GetDashboardRealtime() (*RealtimeData, error) {
	var realtimeData RealtimeData
	realtimeData.CurrentTime = time.Now()

	// 设置查询超时
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// 在线资产数（status = 1）
	if err := s.repo.DB().WithContext(ctx).Model(&model.Asset{}).Where("status = ?", 1).Count(&realtimeData.OnlineAssets).Error; err != nil {
		return nil, fmt.Errorf("failed to count online assets: %w", err)
	}

	// 离线资产数（status != 1）
	if err := s.repo.DB().WithContext(ctx).Model(&model.Asset{}).Where("status != ?", 1).Count(&realtimeData.OfflineAssets).Error; err != nil {
		return nil, fmt.Errorf("failed to count offline assets: %w", err)
	}

	// 最近活动（最近10条记录）
	var recentAssets []model.Asset
	err := s.repo.DB().WithContext(ctx).Model(&model.Asset{}).
		Select("create_time, domain, ip").
		Order("create_time DESC").
		Limit(10).
		Find(&recentAssets).Error
	if err != nil {
		return nil, fmt.Errorf("failed to load recent activity: %w", err)
	}

	for _, asset := range recentAssets {
		realtimeData.RecentActivity = append(realtimeData.RecentActivity, biz.Activity{
			Time:   asset.CreateTime.Format(time.RFC3339),
			Action: "新增资产",
			Asset:  asset.Domain,
			IP:     asset.IP,
		})
	}

	return &realtimeData, nil
}

// getPortRisk 获取端口风险等级
func getPortRisk(port string) string {
	highRiskPorts := map[string]bool{
		"22":    true, // SSH
		"23":    true, // Telnet
		"21":    true, // FTP
		"3389":  true, // RDP
		"1433":  true, // SQL Server
		"3306":  true, // MySQL
		"5432":  true, // PostgreSQL
		"6379":  true, // Redis
		"27017": true, // MongoDB
	}

	if highRiskPorts[port] {
		return "高危"
	}

	mediumRiskPorts := map[string]bool{
		"80":   true, // HTTP
		"443":  true, // HTTPS
		"8080": true, // HTTP Proxy
		"8443": true, // HTTPS Proxy
	}

	if mediumRiskPorts[port] {
		return "中危"
	}

	return "低危"
}

// ListDomainsPaged 支持 query 模糊查询、分页、超时
func (s *AssetService) ListDomainsPaged(query string, offset, limit int) ([]string, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	db := s.repo.DB().WithContext(ctx).Model(&model.Asset{}).Where("domain != ''")
	if query != "" {
		db = db.Where("domain LIKE ?", "%"+query+"%")
	}
	var total int64
	if err := db.Distinct("domain").Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var domains []string
	if err := db.Distinct("domain").Order("domain").Offset(offset).Limit(limit).Pluck("domain", &domains).Error; err != nil {
		return nil, 0, err
	}
	return domains, total, nil
}

func (s *AssetService) GetIPsByDomain(domain string) ([]string, error) {
	return s.repo.GetIPsByDomain(domain)
}

func (s *AssetService) CountIPsByDomain(domain string) (int64, error) {
	return s.repo.CountIPsByDomain(domain)
}

func (s *AssetService) GetDomainsByIP(ip string) ([]string, error) {
	return s.repo.GetDomainsByIP(ip)
}

// QueryAssets 资产自定义DSL查询（支持复杂表达式）
func (s *AssetService) QueryAssets(query string, offset, limit int) ([]model.Asset, int64, error) {
	tokens, err := biz.Tokenize(query)
	if err != nil {
		return nil, 0, biz.QueryErrorf("query syntax error: %v", err)
	}
	expr, err := biz.ParseExpr(tokens)
	if err != nil {
		return nil, 0, err
	}
	return s.repo.QueryByExpr(expr, offset, limit)
}

// 游标分页：按 id 倒序
func (s *AssetService) ListAssetsSeek(lastID int64, limit int) ([]model.Asset, error) {
	return s.repo.ListSeek(lastID, limit)
}

// DSL 查询游标分页：按 id 倒序
func (s *AssetService) QueryAssetsSeek(query string, lastID int64, limit int) ([]model.Asset, error) {
	tokens, err := biz.Tokenize(query)
	if err != nil {
		return nil, biz.QueryErrorf("query syntax error: %v", err)
	}
	expr, err := biz.ParseExpr(tokens)
	if err != nil {
		return nil, err
	}
	return s.repo.QueryByExprSeek(expr, lastID, limit)
}

// 带 query 条件的统计
// GetTags 获取所有标签及数量
func (s *AssetService) GetTags() ([]model.TagStat, error) {
	return s.repo.ListAllTags()
}

// GetAssetsByTag 查询某标签下的资产
func (s *AssetService) GetAssetsByTag(tagName string, offset, limit int) ([]model.Asset, int64, error) {
	return s.repo.ListAssetsByTag(tagName, offset, limit)
}

func (s *AssetService) GetFullStatsWithQuery(query string) (*FullStats, error) {
	tokens, err := biz.Tokenize(query)
	if err != nil {
		return nil, biz.QueryErrorf("query syntax error: %v", err)
	}
	expr, err := biz.ParseExpr(tokens)
	if err != nil {
		return nil, err
	}

	// 1. 构建基础查询
	sqlWhere, args, err := data.BuildSQLFromExpr(expr)
	if err != nil {
		return nil, err
	}

	// 如果sqlWhere为空，使用默认条件避免SQL语法错误
	if sqlWhere == "" {
		sqlWhere = "1=1"
		args = []interface{}{}
	}

	// 2. 并行执行多个统计任务
	var wg sync.WaitGroup
	errChan := make(chan error, 5)

	// 地理统计
	var regionList []*biz.RegionNode
	wg.Add(1)
	go func() {
		defer wg.Done()
		// 使用优化查询获取地理数据
		type GeoResult struct {
			IP          string
			Country     string
			Province    string
			CountryIcon string
		}

		var results []GeoResult

		// 构建查询
		geoQuery := s.repo.DB().Raw(`
			SELECT 
				a.ip, 
				COALESCE(NULLIF(a.country, ''), '未知') AS country,
				a.province,
				a.country_icon
			FROM assets a
			JOIN (
				SELECT ip, MAX(id) AS max_id
				FROM assets
				WHERE `+sqlWhere+`
				GROUP BY ip
				LIMIT 100000
			) AS latest ON a.id = latest.max_id
		`, args...)

		if err := geoQuery.Scan(&results).Error; err != nil {
			errChan <- fmt.Errorf("geographic stats failed: %w", err)
			return
		}

		// 内存聚合处理
		countryMap := make(map[string]*biz.RegionNode)
		provinceMap := make(map[string]map[string]int64) // country -> province -> count

		for _, r := range results {
			country := r.Country

			// 国家计数
			if _, ok := countryMap[country]; !ok {
				countryMap[country] = &biz.RegionNode{
					Id:       country,
					Name:     country,
					Icon:     r.CountryIcon,
					Num:      0,
					Children: []*biz.RegionNode{},
				}
			}
			countryMap[country].Num++

			// 省份计数
			if r.Province != "" {
				if _, ok := provinceMap[country]; !ok {
					provinceMap[country] = make(map[string]int64)
				}
				provinceMap[country][r.Province]++
			}
		}

		// 构建省份节点
		for country, provinces := range provinceMap {
			node, ok := countryMap[country]
			if !ok {
				continue
			}

			node.Children = make([]*biz.RegionNode, 0, len(provinces))
			for province, count := range provinces {
				node.Children = append(node.Children, &biz.RegionNode{
					Id:       country + "___" + province,
					Name:     province,
					Num:      int(count),
					Icon:     "",
					Children: []*biz.RegionNode{},
				})
			}
		}

		// 转换为列表
		regionList = make([]*biz.RegionNode, 0, len(countryMap))
		for _, v := range countryMap {
			regionList = append(regionList, v)
		}
	}()

	// 年份统计
	var years []biz.YearStat
	wg.Add(1)
	go func() {
		defer wg.Done()
		query := s.repo.DB().Raw(`
			SELECT TO_CHAR(create_time, 'YYYY') AS year, COUNT(*) AS num
			FROM assets
			WHERE `+sqlWhere+`
			GROUP BY TO_CHAR(create_time, 'YYYY')
			ORDER BY num DESC
		`, args...)

		if err := query.Scan(&years).Error; err != nil {
			errChan <- fmt.Errorf("yearly stats failed: %w", err)
		}
	}()

	// 唯一IP统计
	var ipCount int64
	wg.Add(1)
	go func() {
		defer wg.Done()
		query := s.repo.DB().Raw(`
			SELECT COUNT(DISTINCT ip) 
			FROM assets 
			WHERE `+sqlWhere+`
		`, args...)

		if err := query.Scan(&ipCount).Error; err != nil {
			errChan <- fmt.Errorf("IP stats failed: %w", err)
		}
	}()

	// 端口/协议/组件统计
	portMap := map[string]int64{}
	protocolMap := map[string]int64{}
	componentMap := map[string]int64{}

	wg.Add(1)
	go func() {
		defer wg.Done()
		// 只查最近一年，避免全表扫描
		oneYearAgo := time.Now().AddDate(-1, 0, 0)

		// 使用流式查询处理context
		contextQuery := s.repo.DB().Model(&model.Asset{}).Select("context")
		if sqlWhere != "" {
			contextQuery = contextQuery.Where(sqlWhere, args...)
		}
		contextQuery = contextQuery.Where("create_time >= ?", oneYearAgo).Limit(100000)

		rows, err := contextQuery.Rows()
		if err != nil {
			errChan <- fmt.Errorf("context query failed: %w", err)
			return
		}
		defer rows.Close()

		for rows.Next() {
			var contextStr string
			if err := rows.Scan(&contextStr); err != nil {
				continue
			}

			// 解析context
			var data map[string]interface{}
			if err := json.Unmarshal([]byte(contextStr), &data); err != nil {
				continue
			}

			// 提取字段函数
			parseField := func(field string) []string {
				if val, ok := data[field]; ok {
					if arr, ok := val.([]interface{}); ok {
						result := make([]string, 0, len(arr))
						for _, v := range arr {
							if s, ok := v.(string); ok {
								result = append(result, s)
							}
						}
						return result
					}
				}
				return nil
			}

			for _, p := range parseField("ports") {
				portMap[p]++
			}
			for _, p := range parseField("protocol") {
				protocolMap[p]++
			}
			for _, c := range parseField("component") {
				componentMap[c]++
			}
		}
	}()

	// 等待所有任务完成
	wg.Wait()
	close(errChan)

	// 检查错误
	for err := range errChan {
		fmt.Printf("[GetFullStatsWithQuery] %v\n", err)
		return nil, fmt.Errorf("failed to compute task stats: %w", err)
	}

	// 转换结果为最终格式
	convertMap := func(m map[string]int64) []biz.NameNumStat {
		result := make([]biz.NameNumStat, 0, len(m))
		for k, v := range m {
			result = append(result, biz.NameNumStat{Name: k, Num: v})
		}
		return result
	}

	ports := convertMap(portMap)
	protocols := convertMap(protocolMap)
	components := convertMap(componentMap)

	return &FullStats{
		Region:    regionList,
		Year:      years,
		Port:      ports,
		Protocol:  protocols,
		Component: components,
		IP:        ipCount,
	}, nil
}
