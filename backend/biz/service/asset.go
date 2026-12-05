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

	"gorm.io/gorm"
	"time"
)

type AssetService struct {
	repo *data.AssetRepo
}

func NewAssetService(repo *data.AssetRepo) *AssetService {
	return &AssetService{repo}
}

// RestrictToProjects returns a service that only lists assets linked to the
// given projects. An empty list matches nothing.
func (s *AssetService) RestrictToProjects(ids []uint) *AssetService {
	if s == nil || s.repo == nil {
		return s
	}
	return &AssetService{repo: s.repo.RestrictToProjects(ids)}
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

	return nil
}

type AssetStats struct {
	IPCount      int64 `json:"ip_count"`
	CountryCount int64 `json:"country_count"`
	PortCount    int64 `json:"port_count"`
}

func (s *AssetService) GetStats() (*AssetStats, error) {
	var ipCount int64
	var countryCount int64
	var portCount int64

	if err := s.repo.DB().Model(&model.Asset{}).Distinct("ip").Count(&ipCount).Error; err != nil {
		return nil, err
	}

	if err := s.repo.DB().Model(&model.Asset{}).Where("country_code != ''").Distinct("country_code").Count(&countryCount).Error; err != nil {
		return nil, err
	}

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

func parsePortsFromContext(contextStr string) []string {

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

func (s *AssetService) GetFullStats() (*FullStats, error) {
	ctx := context.Background()
	redisCli := data.RedisClient()
	cacheKey := "assets:full_stats"
	load := func() *FullStats {
		if val, err := redisCli.Get(ctx, cacheKey).Result(); err == nil {
			var stats FullStats
			if err := json.Unmarshal([]byte(val), &stats); err == nil {
				return &stats
			}
		}
		return nil
	}
	if stats := load(); stats != nil {
		return stats, nil
	}
	if err := s.refreshFullStats(); err != nil {
		return nil, err
	}
	if stats := load(); stats != nil {
		return stats, nil
	}
	return &FullStats{}, nil
}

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

	if len(region) == 0 && len(years) == 0 && len(ports) == 0 && len(protocols) == 0 && len(components) == 0 && ipCount == 0 {
		fmt.Printf("[FullStats] empty result; returning an empty structure\n")
	}
	return nil
}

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

type RegionNode struct {
	Id       string        `json:"id"`
	Name     string        `json:"name"`
	Num      int           `json:"num"`
	Icon     string        `json:"icon"`
	Children []*RegionNode `json:"children"`
}

func (s *AssetService) GetGeoStats() ([]*biz.RegionNode, error) {

	type GeoResult struct {
		IP          string
		Country     string
		Province    string
		CountryIcon string
	}

	var results []GeoResult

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

	countryMap := make(map[string]*biz.RegionNode)
	provinceMap := make(map[string]map[string]int)

	for _, r := range results {
		country := r.Country
		if country == "" {
			country = "未知"
		}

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

		if r.Province != "" {
			if _, ok := provinceMap[country]; !ok {
				provinceMap[country] = make(map[string]int)
			}
			provinceMap[country][r.Province]++
		}
	}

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
				Num:      count,
				Icon:     "",
				Children: []*biz.RegionNode{},
			})
		}
	}

	regionList := make([]*biz.RegionNode, 0, len(countryMap))
	for _, v := range countryMap {
		regionList = append(regionList, v)
	}

	return regionList, nil
}

type DashboardAssetSummary struct {
	ID          int64  `json:"id"`
	IP          string `json:"ip,omitempty"`
	Domain      string `json:"domain,omitempty"`
	Port        string `json:"port,omitempty"`
	Title       string `json:"title,omitempty"`
	UniqueKey   string `json:"unique_key"`
	FirstSeenAt string `json:"first_seen_at,omitempty"`
	LastSeenAt  string `json:"last_seen_at,omitempty"`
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
	WeekUpdated    int64 `json:"week_updated"`
	Last7Added     int64 `json:"last7_added"`

	TotalProjects         int64                   `json:"total_projects"`
	TotalTasks            int64                   `json:"total_tasks"`
	RunningTasks          int64                   `json:"running_tasks"`
	QueuedTasks           int64                   `json:"queued_tasks"`
	TotalFingerprints     int64                   `json:"total_fingerprints"`
	TotalRedteamCommands  int64                   `json:"total_redteam_commands"`
	TotalVulns            int64                   `json:"total_vulns"`
	ProjectStats          []ProjectStatItem       `json:"project_stats"`
	TopTasks              []TaskStatItem          `json:"top_tasks"`
	TodayNewAssets        []DashboardAssetSummary `json:"today_new_assets"`
	ThisWeekNewAssets     []DashboardAssetSummary `json:"this_week_new_assets"`
	ThisWeekUpdatedAssets []DashboardAssetSummary `json:"this_week_updated_assets"`
	DailyNew              []DailyStat             `json:"daily_new"`
}

type ProjectStatItem struct {
	ProjectID   uint   `json:"project_id"`
	ProjectName string `json:"project_name"`
	AssetCount  int64  `json:"asset_count"`
	TaskCount   int64  `json:"task_count"`
	TokenUsage  int64  `json:"token_usage"`
}

type TaskStatItem struct {
	TaskID     uint   `json:"task_id"`
	TaskName   string `json:"task_name"`
	AssetCount int64  `json:"asset_count"`
	TokenUsage int64  `json:"token_usage"`
}

func (s *AssetService) GetDashboardOverview() (*DashboardOverview, error) {
	var overview DashboardOverview

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	errChan := make(chan error, 9)

	wg.Add(1)
	go func() {
		defer wg.Done()

		err := s.repo.DB().WithContext(ctx).Raw(`
			SELECT reltuples::bigint AS total_assets
			FROM pg_class
			WHERE relname = 'assets'
		`).Scan(&overview.TotalAssets).Error

		if err != nil || overview.TotalAssets < 200000 {
			if err := s.repo.DB().WithContext(ctx).Model(&model.Asset{}).Count(&overview.TotalAssets).Error; err != nil {
				errChan <- fmt.Errorf("failed to count assets: %w", err)
			}
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()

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

	today := dashboardDayStart(time.Now())
	weekStart := dashboardWeekStart(today)
	monthStart := dashboardMonthStart(today)
	last7Start := today.AddDate(0, 0, -6)

	wg.Add(1)
	go func() {
		defer wg.Done()
		err := s.repo.DB().WithContext(ctx).Raw(`
			SELECT COUNT(*) as today_added
			FROM assets
			WHERE create_time >= ?
		`, today.UTC()).Scan(&overview.TodayAdded).Error
		if err != nil {
			errChan <- fmt.Errorf("failed to count today's new assets: %w", err)
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		err := s.repo.DB().WithContext(ctx).Raw(`
			SELECT COUNT(*) as week_added
			FROM assets
			WHERE create_time >= ?
		`, weekStart.UTC()).Scan(&overview.WeekAdded).Error
		if err != nil {
			errChan <- fmt.Errorf("failed to count this week's new assets: %w", err)
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		err := s.repo.DB().WithContext(ctx).Raw(`
			SELECT COUNT(*) as month_added
			FROM assets
			WHERE create_time >= ?
		`, monthStart.UTC()).Scan(&overview.MonthAdded).Error
		if err != nil {
			errChan <- fmt.Errorf("failed to count this month's new assets: %w", err)
		}
	}()

	wg.Wait()
	close(errChan)

	for err := range errChan {
		return nil, err
	}

	var totalProjects, totalTasks, totalFingerprints, totalRedteam int64
	s.repo.DB().Table("projects").Count(&totalProjects)
	s.repo.DB().Table("scan_tasks").Count(&totalTasks)
	s.repo.DB().Table("scan_tasks").Where("status IN ?", []string{"running", "dispatched", "pausing"}).Count(&overview.RunningTasks)
	s.repo.DB().Table("scan_tasks").Where("status IN ?", []string{"pending", "retry_wait", "interrupted"}).Count(&overview.QueuedTasks)

	s.repo.DB().Table("assets").Where(`context LIKE '%"finger":"_%'`).Count(&totalFingerprints)
	s.repo.DB().Table("vuln").Count(&totalRedteam)
	overview.TotalProjects = totalProjects
	overview.TotalTasks = totalTasks
	overview.TotalFingerprints = totalFingerprints
	overview.TotalRedteamCommands = totalRedteam
	overview.TotalVulns = totalRedteam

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

	var taskCounts []struct {
		ProjectID uint
		N         int64
	}
	s.repo.DB().Table("scan_tasks").Select("project_id AS project_id, count(*) AS n").
		Where("project_id IS NOT NULL").Group("project_id").Scan(&taskCounts)
	byProject := map[uint]int64{}
	for _, r := range taskCounts {
		byProject[r.ProjectID] = r.N
	}
	for i := range overview.ProjectStats {
		overview.ProjectStats[i].TaskCount = byProject[overview.ProjectStats[i].ProjectID]
	}

	s.repo.DB().Model(&model.Asset{}).
		Where("update_time >= ? AND create_time < ?", last7Start.UTC(), last7Start.UTC()).
		Count(&overview.WeekUpdated)
	s.repo.DB().Model(&model.Asset{}).
		Where("create_time >= ?", last7Start.UTC()).
		Count(&overview.Last7Added)

	var todayAssets, weekNew, weekUpdated []model.Asset
	s.repo.DB().Select("id", "ip", "domain", "hash", "context", "create_time", "update_time").
		Where("create_time >= ?", today.UTC()).Order("id DESC").Limit(12).Find(&todayAssets)
	s.repo.DB().Select("id", "ip", "domain", "hash", "context", "create_time", "update_time").
		Where("create_time >= ?", last7Start.UTC()).Order("id DESC").Limit(50).Find(&weekNew)
	s.repo.DB().Select("id", "ip", "domain", "hash", "context", "create_time", "update_time").
		Where("update_time >= ? AND create_time < ?", last7Start.UTC(), last7Start.UTC()).
		Order("update_time DESC").Limit(50).Find(&weekUpdated)
	overview.TodayNewAssets = summarizeDashboardAssets(todayAssets)
	overview.ThisWeekNewAssets = summarizeDashboardAssets(weekNew)
	overview.ThisWeekUpdatedAssets = summarizeDashboardAssets(weekUpdated)

	var createdAt []time.Time
	s.repo.DB().Model(&model.Asset{}).Where("create_time >= ?", last7Start.UTC()).Pluck("create_time", &createdAt)
	dayCounts := map[string]int64{}
	for _, ts := range createdAt {
		dayCounts[ts.In(dashboardLocation()).Format("2006-01-02")]++
	}
	overview.DailyNew = make([]DailyStat, 0, 7)
	for i := 0; i < 7; i++ {
		d := last7Start.AddDate(0, 0, i).Format("2006-01-02")
		overview.DailyNew = append(overview.DailyNew, DailyStat{Date: d, Count: dayCounts[d]})
	}

	return &overview, nil
}


func (s *AssetService) GetDashboardOverviewForProjects(ids []uint) (*DashboardOverview, error) {
	var overview DashboardOverview
	if len(ids) == 0 {
		overview.ProjectStats = []ProjectStatItem{}
		overview.TopTasks = []TaskStatItem{}
		overview.TodayNewAssets = []DashboardAssetSummary{}
		overview.ThisWeekNewAssets = []DashboardAssetSummary{}
		overview.ThisWeekUpdatedAssets = []DashboardAssetSummary{}
		overview.DailyNew = []DailyStat{}
		return &overview, nil
	}
	db := s.repo.DB()
	assetQ := func() *gorm.DB {
		return db.Model(&model.Asset{}).Where("id IN (SELECT asset_id FROM asset_tasks WHERE project_id IN ?)", ids)
	}
	assetQ().Count(&overview.TotalAssets)
	assetQ().Where("ip != ''").Distinct("ip").Count(&overview.UniqueIPs)
	assetQ().Where("domain != ''").Distinct("domain").Count(&overview.UniqueDomains)
	assetQ().Where("country_code != ''").Distinct("country_code").Count(&overview.Countries)
	assetQ().Where("status = ?", 1).Count(&overview.ActiveAssets)
	assetQ().Where("status != ?", 1).Count(&overview.InactiveAssets)

	today := dashboardDayStart(time.Now())
	weekStart := dashboardWeekStart(today)
	monthStart := dashboardMonthStart(today)
	last7Start := today.AddDate(0, 0, -6)
	assetQ().Where("create_time >= ?", today.UTC()).Count(&overview.TodayAdded)
	assetQ().Where("create_time >= ?", weekStart.UTC()).Count(&overview.WeekAdded)
	assetQ().Where("create_time >= ?", monthStart.UTC()).Count(&overview.MonthAdded)
	assetQ().Where("update_time >= ? AND create_time < ?", last7Start.UTC(), last7Start.UTC()).Count(&overview.WeekUpdated)
	assetQ().Where("create_time >= ?", last7Start.UTC()).Count(&overview.Last7Added)

	db.Table("projects").Where("id IN ?", ids).Count(&overview.TotalProjects)
	db.Table("scan_tasks").Where("project_id IN ?", ids).Count(&overview.TotalTasks)
	db.Table("scan_tasks").Where("project_id IN ? AND status IN ?", ids, []string{"running", "dispatched", "pausing"}).Count(&overview.RunningTasks)
	db.Table("scan_tasks").Where("project_id IN ? AND status IN ?", ids, []string{"pending", "retry_wait", "interrupted"}).Count(&overview.QueuedTasks)
	assetQ().Where(`context LIKE '%"finger":"_%'`).Count(&overview.TotalFingerprints)
	db.Table("vuln_assets").
		Where("assets_id IN (SELECT asset_id FROM asset_tasks WHERE project_id IN ?)", ids).
		Distinct("vuln_id").Count(&overview.TotalVulns)
	overview.TotalRedteamCommands = overview.TotalVulns

	var projRows []struct {
		ID    uint
		Name  string
		Count int64
	}
	db.Table("projects").
		Select("projects.id AS id, projects.name AS name, COUNT(DISTINCT asset_tasks.asset_id) AS count").
		Joins("LEFT JOIN asset_tasks ON asset_tasks.project_id = projects.id").
		Where("projects.id IN ?", ids).
		Group("projects.id, projects.name").
		Order("count DESC").Limit(8).Scan(&projRows)
	for _, r := range projRows {
		overview.ProjectStats = append(overview.ProjectStats, ProjectStatItem{ProjectID: r.ID, ProjectName: r.Name, AssetCount: r.Count})
	}
	var taskRows []struct {
		ID    uint
		Name  string
		Count int64
	}
	db.Table("scan_tasks").
		Select("scan_tasks.id AS id, scan_tasks.name AS name, COUNT(DISTINCT asset_tasks.asset_id) AS count").
		Joins("LEFT JOIN asset_tasks ON asset_tasks.task_id = scan_tasks.id").
		Where("scan_tasks.project_id IN ?", ids).
		Group("scan_tasks.id, scan_tasks.name").
		Order("count DESC").Limit(8).Scan(&taskRows)
	for _, r := range taskRows {
		overview.TopTasks = append(overview.TopTasks, TaskStatItem{TaskID: r.ID, TaskName: r.Name, AssetCount: r.Count})
	}
	var taskCounts []struct {
		ProjectID uint
		N         int64
	}
	db.Table("scan_tasks").Select("project_id AS project_id, count(*) AS n").
		Where("project_id IN ?", ids).Group("project_id").Scan(&taskCounts)
	byProject := map[uint]int64{}
	for _, r := range taskCounts {
		byProject[r.ProjectID] = r.N
	}
	for i := range overview.ProjectStats {
		overview.ProjectStats[i].TaskCount = byProject[overview.ProjectStats[i].ProjectID]
	}

	var todayAssets, weekNew, weekUpdated []model.Asset
	assetQ().Select("id", "ip", "domain", "hash", "context", "create_time", "update_time").
		Where("create_time >= ?", today.UTC()).Order("id DESC").Limit(12).Find(&todayAssets)
	assetQ().Select("id", "ip", "domain", "hash", "context", "create_time", "update_time").
		Where("create_time >= ?", last7Start.UTC()).Order("id DESC").Limit(50).Find(&weekNew)
	assetQ().Select("id", "ip", "domain", "hash", "context", "create_time", "update_time").
		Where("update_time >= ? AND create_time < ?", last7Start.UTC(), last7Start.UTC()).
		Order("update_time DESC").Limit(50).Find(&weekUpdated)
	overview.TodayNewAssets = summarizeDashboardAssets(todayAssets)
	overview.ThisWeekNewAssets = summarizeDashboardAssets(weekNew)
	overview.ThisWeekUpdatedAssets = summarizeDashboardAssets(weekUpdated)

	var createdAt []time.Time
	assetQ().Where("create_time >= ?", last7Start.UTC()).Pluck("create_time", &createdAt)
	dayCounts := map[string]int64{}
	for _, ts := range createdAt {
		dayCounts[ts.In(dashboardLocation()).Format("2006-01-02")]++
	}
	overview.DailyNew = make([]DailyStat, 0, 7)
	for i := 0; i < 7; i++ {
		d := last7Start.AddDate(0, 0, i).Format("2006-01-02")
		overview.DailyNew = append(overview.DailyNew, DailyStat{Date: d, Count: dayCounts[d]})
	}
	return &overview, nil
}

func dashboardPort(ctx map[string]any) string {
	if ctx == nil {
		return ""
	}
	if p, ok := ctx["port"]; ok && p != nil {
		s := strings.TrimSpace(fmt.Sprintf("%v", p))
		if s != "" && s != "<nil>" {
			return s
		}
	}
	switch v := ctx["ports"].(type) {
	case []any:
		for _, item := range v {
			s := strings.TrimSpace(fmt.Sprintf("%v", item))
			if s != "" && s != "<nil>" {
				return s
			}
		}
	case []string:
		for _, s := range v {
			s = strings.TrimSpace(s)
			if s != "" {
				return s
			}
		}
	case string:
		for _, s := range strings.Split(v, ",") {
			s = strings.TrimSpace(s)
			if s != "" {
				return s
			}
		}
	}
	return ""
}

func summarizeDashboardAssets(assets []model.Asset) []DashboardAssetSummary {
	out := make([]DashboardAssetSummary, 0, len(assets))
	for _, a := range assets {
		item := DashboardAssetSummary{
			ID:        a.ID,
			IP:        a.IP,
			Domain:    a.Domain,
			UniqueKey: a.Hash,
		}
		if !a.CreateTime.IsZero() {
			item.FirstSeenAt = a.CreateTime.UTC().Format(time.RFC3339)
		}
		if !a.UpdateTime.IsZero() {
			item.LastSeenAt = a.UpdateTime.UTC().Format(time.RFC3339)
		}
		if a.Context != "" {
			var ctx map[string]any
			if json.Unmarshal([]byte(a.Context), &ctx) == nil {
				if title, ok := ctx["title"].(string); ok {
					item.Title = title
				}
				item.Port = dashboardPort(ctx)
			}
		}
		out = append(out, item)
	}
	return out
}

type DashboardTrends struct {
	DailyStats   []biz.DailyStat   `json:"daily_stats"`
	MonthlyStats []biz.MonthlyStat `json:"monthly_stats"`
	YearlyStats  []biz.YearlyStat  `json:"yearly_stats"`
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

func (s *AssetService) GetDashboardTrends() (*DashboardTrends, error) {
	var trends DashboardTrends

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	errChan := make(chan error, 3)

	wg.Add(1)
	go func() {
		defer wg.Done()
		var dailyRows []struct {
			Date  string
			Count int64
		}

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

	wg.Wait()
	close(errChan)

	for err := range errChan {
		return nil, err
	}

	return &trends, nil
}

type GeographicData struct {
	TopCountries []biz.CountryStat  `json:"top_countries"`
	TopProvinces []biz.ProvinceStat `json:"top_provinces"`
	WorldMap     []biz.WorldMapItem `json:"world_map"`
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

func (s *AssetService) GetDashboardGeographic() (*GeographicData, error) {
	var geoData GeographicData

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	errChan := make(chan error, 3)

	wg.Add(1)
	go func() {
		defer wg.Done()
		var countryRows []struct {
			Country     string
			CountryCode string
			Count       int64
			Icon        string
		}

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

	wg.Wait()
	close(errChan)

	for err := range errChan {
		return nil, err
	}

	return &geoData, nil
}

type SecurityData struct {
	TopPorts        []biz.PortStat      `json:"top_ports"`
	TopProtocols    []biz.ProtocolStat  `json:"top_protocols"`
	Components      []biz.ComponentStat `json:"components"`
	Vulnerabilities []biz.VulnStat      `json:"vulnerabilities"`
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

func (s *AssetService) GetDashboardSecurity() (*SecurityData, error) {
	var securityData SecurityData

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	errChan := make(chan error, 4)

	wg.Add(1)
	go func() {
		defer wg.Done()
		var portRows []struct {
			Port  string
			Count int64
		}

		err := s.repo.DB().WithContext(ctx).Raw(`
			SELECT
				context::jsonb->'ports'->>0 as port,
				COUNT(*) as count
			FROM assets
			WHERE context IS JSON OBJECT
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
			WHERE context IS JSON OBJECT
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
			WHERE context IS JSON OBJECT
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
					Version:   "",
				})
			}
		}
	}()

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
			WHERE context IS JSON OBJECT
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
					Level: "未知",
				})
			}
		}
	}()

	wg.Wait()
	close(errChan)

	for err := range errChan {
		return nil, err
	}

	return &securityData, nil
}

type RealtimeData struct {
	CurrentTime    time.Time      `json:"current_time"`
	OnlineAssets   int64          `json:"online_assets"`
	OfflineAssets  int64          `json:"offline_assets"`
	RecentActivity []biz.Activity `json:"recent_activity"`
}

func (s *AssetService) GetDashboardRealtime() (*RealtimeData, error) {
	var realtimeData RealtimeData
	realtimeData.CurrentTime = time.Now()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := s.repo.DB().WithContext(ctx).Model(&model.Asset{}).Where("status = ?", 1).Count(&realtimeData.OnlineAssets).Error; err != nil {
		return nil, fmt.Errorf("failed to count online assets: %w", err)
	}

	if err := s.repo.DB().WithContext(ctx).Model(&model.Asset{}).Where("status != ?", 1).Count(&realtimeData.OfflineAssets).Error; err != nil {
		return nil, fmt.Errorf("failed to count offline assets: %w", err)
	}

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

func getPortRisk(port string) string {
	highRiskPorts := map[string]bool{
		"22":    true,
		"23":    true,
		"21":    true,
		"3389":  true,
		"1433":  true,
		"3306":  true,
		"5432":  true,
		"6379":  true,
		"27017": true,
	}

	if highRiskPorts[port] {
		return "高危"
	}

	mediumRiskPorts := map[string]bool{
		"80":   true,
		"443":  true,
		"8080": true,
		"8443": true,
	}

	if mediumRiskPorts[port] {
		return "中危"
	}

	return "低危"
}

func (s *AssetService) ListDomainsPaged(query string, offset, limit int) ([]string, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	db := s.repo.DB().WithContext(ctx).Model(&model.Asset{}).Where("domain != ''")
	if query != "" {
		db = db.Where("LOWER(domain) LIKE LOWER(?)", "%"+query+"%")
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

func (s *AssetService) ListAssetsSeek(lastID int64, limit int) ([]model.Asset, error) {
	return s.repo.ListSeek(lastID, limit)
}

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

func (s *AssetService) GetTags() ([]model.TagStat, error) {
	return s.repo.ListAllTags()
}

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

	sqlWhere, args, err := data.BuildSQLFromExpr(expr)
	if err != nil {
		return nil, err
	}

	if sqlWhere == "" {
		sqlWhere = "1=1"
		args = []interface{}{}
	}

	var wg sync.WaitGroup
	errChan := make(chan error, 5)

	var regionList []*biz.RegionNode
	wg.Add(1)
	go func() {
		defer wg.Done()

		type GeoResult struct {
			IP          string
			Country     string
			Province    string
			CountryIcon string
		}

		var results []GeoResult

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

		countryMap := make(map[string]*biz.RegionNode)
		provinceMap := make(map[string]map[string]int64)

		for _, r := range results {
			country := r.Country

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

			if r.Province != "" {
				if _, ok := provinceMap[country]; !ok {
					provinceMap[country] = make(map[string]int64)
				}
				provinceMap[country][r.Province]++
			}
		}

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

		regionList = make([]*biz.RegionNode, 0, len(countryMap))
		for _, v := range countryMap {
			regionList = append(regionList, v)
		}
	}()

	var years []biz.YearStat
	wg.Add(1)
	go func() {
		defer wg.Done()
		query := s.repo.DB().Raw(`
			SELECT TO_CHAR(create_time, 'YYYY') AS name, COUNT(*) AS num
			FROM assets
			WHERE `+sqlWhere+`
			GROUP BY TO_CHAR(create_time, 'YYYY')
			ORDER BY num DESC
		`, args...)

		if err := query.Scan(&years).Error; err != nil {
			errChan <- fmt.Errorf("yearly stats failed: %w", err)
		}
	}()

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

	portMap := map[string]int64{}
	protocolMap := map[string]int64{}
	componentMap := map[string]int64{}

	wg.Add(1)
	go func() {
		defer wg.Done()

		oneYearAgo := time.Now().AddDate(-1, 0, 0)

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

			var data map[string]interface{}
			if err := json.Unmarshal([]byte(contextStr), &data); err != nil {
				continue
			}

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

	wg.Wait()
	close(errChan)

	for err := range errChan {
		fmt.Printf("[GetFullStatsWithQuery] %v\n", err)
		return nil, fmt.Errorf("failed to compute task stats: %w", err)
	}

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
