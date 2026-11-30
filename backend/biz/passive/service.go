package passive

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Service struct {
	DB   *gorm.DB
	Pub  *node.Publisher
	HTTP HTTPDoer

	mu   sync.Mutex
	busy map[uint]context.CancelFunc
}

func NewService(db *gorm.DB, pub *node.Publisher) *Service {
	return &Service{DB: db, Pub: pub, busy: map[uint]context.CancelFunc{}}
}

func (s *Service) creds() Credentials {
	return Credentials{
		FOFAEmail:  node.GetSetting(s.DB, SettingFOFAEmail),
		FOFAKey:    node.GetSetting(s.DB, SettingFOFAKey),
		HunterKey:  node.GetSetting(s.DB, SettingHunterKey),
		QuakeKey:   node.GetSetting(s.DB, SettingQuakeKey),
	}
}

type PlatformQuery struct {
	Platform string `json:"platform"`
	Query    string `json:"query"`
}

type CountRequest struct {
	Platforms []PlatformQuery `json:"platforms"`
}

func (s *Service) Count(ctx context.Context, req CountRequest) ([]CountResult, error) {
	queries, err := normalizeQueries(req.Platforms)
	if err != nil {
		return nil, err
	}
	creds := s.creds()
	out := make([]CountResult, 0, len(queries))
	for _, pq := range queries {
		res, err := s.vendorCount(ctx, creds, pq.Platform, pq.Query)
		if err != nil {
			out = append(out, CountResult{Platform: pq.Platform, Query: pq.Query, Error: err.Error()})
			continue
		}
		out = append(out, res)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("select at least one platform and enter its query syntax")
	}
	return out, nil
}

type PullRequest struct {
	Name      string           `json:"name"`
	Platforms []PlatformQuery  `json:"platforms"`
	Size      int              `json:"size"`
	ProjectID *uint            `json:"project_id"`
}

func (s *Service) StartPull(ctx context.Context, req PullRequest) (*Job, error) {
	queries, err := normalizeQueries(req.Platforms)
	if err != nil {
		return nil, err
	}
	size := req.Size
	if size <= 0 {
		size = DefaultPull
	}
	if size > MaxPullSize {
		size = MaxPullSize
	}
	plats := make([]string, 0, len(queries))
	qmap := map[string]string{}
	for _, pq := range queries {
		plats = append(plats, pq.Platform)
		qmap[pq.Platform] = pq.Query
	}
	qjson, _ := json.Marshal(qmap)
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "Passive mapping " + time.Now().Format("2006-01-02 15:04")
	}
	job := &Job{
		Name:      name,
		Platforms: strings.Join(plats, ","),
		Queries:   string(qjson),
		Requested: size,
		Status:    JobPulling,
		ProjectID: req.ProjectID,
	}
	if err := s.DB.Create(job).Error; err != nil {
		return nil, err
	}
	runCtx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	s.mu.Lock()
	s.busy[job.ID] = cancel
	s.mu.Unlock()
	go func() {
		defer func() {
			cancel()
			s.mu.Lock()
			delete(s.busy, job.ID)
			s.mu.Unlock()
		}()
		s.runPull(runCtx, job.ID, queries, size)
	}()
	return job, nil
}

func (s *Service) runPull(ctx context.Context, jobID uint, queries []PlatformQuery, size int) {
	creds := s.creds()
	totals := map[string]int64{}
	var lastErr string
	per := size
	if len(queries) > 1 {
		// Pull up to `size` records in total, split evenly but at least 1 each.
		per = size / len(queries)
		if per < 1 {
			per = 1
		}
	}
	got := 0
	for _, pq := range queries {
		if got >= size {
			break
		}
		want := per
		if want > size-got {
			want = size - got
		}
		total, n, err := s.vendorPull(ctx, creds, pq.Platform, pq.Query, want, func(recs []Record) error {
			if err := s.insertRecords(jobID, recs); err != nil {
				return err
			}
			var actual int64
			s.DB.Model(&Asset{}).Where("job_id = ?", jobID).Count(&actual)
			s.DB.Model(&Job{}).Where("id = ?", jobID).Updates(map[string]any{"progress": actual, "actual": actual})
			return nil
		})
		totals[pq.Platform] = total
		got += n
		if err != nil {
			lastErr = err.Error()
		}
	}
	tj, _ := json.Marshal(totals)
	var actual int64
	s.DB.Model(&Asset{}).Where("job_id = ?", jobID).Count(&actual)
	now := time.Now()
	status := JobCompleted
	if lastErr != "" && actual == 0 {
		status = JobFailed
	}
	s.DB.Model(&Job{}).Where("id = ?", jobID).Updates(map[string]any{
		"totals": string(tj), "actual": actual, "progress": actual,
		"status": status, "error": lastErr, "finished_at": now,
	})
}

func (s *Service) insertRecords(jobID uint, recs []Record) error {
	if len(recs) == 0 {
		return nil
	}
	seen := map[string]struct{}{}
	rows := make([]Asset, 0, len(recs))
	for _, r := range recs {
		key := r.DedupKey()
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		raw := r.RawJSON
		if len(raw) > 4096 {
			raw = raw[:4096]
		}
		rows = append(rows, Asset{
			JobID:    jobID,
			Platform: r.Platform,
			IP:       r.IP,
			Port:     r.Port,
			Host:     r.Host,
			Domain:   r.Domain,
			URL:      r.URL,
			Title:    r.Title,
			Protocol: r.Protocol,
			Country:  r.Country,
			City:     r.City,
			Server:   r.Server,
			Org:      r.Org,
			DedupKey: key,
			RawJSON:  raw,
		})
	}
	if len(rows) == 0 {
		return nil
	}
	return s.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error
}

func (s *Service) ListJobs(limit, offset int) ([]Job, int64, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	var total int64
	if err := s.DB.Model(&Job{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var jobs []Job
	err := s.DB.Order("id DESC").Offset(offset).Limit(limit).Find(&jobs).Error
	return jobs, total, err
}

func (s *Service) GetJob(id uint) (*Job, error) {
	var j Job
	if err := s.DB.First(&j, id).Error; err != nil {
		return nil, err
	}
	return &j, nil
}

type AssetList struct {
	Items []Asset `json:"items"`
	Total int64   `json:"total"`
}

func (s *Service) ListAssets(jobID uint, platform string, limit, offset int) (*AssetList, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	q := s.DB.Model(&Asset{}).Where("job_id = ?", jobID)
	if p := strings.TrimSpace(platform); p != "" {
		q = q.Where("platform = ?", p)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, err
	}
	var items []Asset
	if err := q.Order("id ASC").Offset(offset).Limit(limit).Find(&items).Error; err != nil {
		return nil, err
	}
	return &AssetList{Items: items, Total: total}, nil
}

func (s *Service) DeleteJob(id uint) error {
	s.mu.Lock()
	if cancel, ok := s.busy[id]; ok {
		cancel()
	}
	s.mu.Unlock()
	return s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("job_id = ?", id).Delete(&Asset{}).Error; err != nil {
			return err
		}
		res := tx.Delete(&Job{}, id)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}

type ScanFromJobRequest struct {
	node.TaskRequest
	AssetIDs []uint `json:"asset_ids"`
	All      bool   `json:"all"`
}

func (s *Service) ResolveTargets(jobID uint, assetIDs []uint, all bool) ([]string, error) {
	var job Job
	if err := s.DB.First(&job, jobID).Error; err != nil {
		return nil, fmt.Errorf("passive mapping job not found")
	}
	q := s.DB.Model(&Asset{}).Where("job_id = ?", jobID)
	if !all && len(assetIDs) > 0 {
		q = q.Where("id IN ?", assetIDs)
	} else if !all {
		return nil, fmt.Errorf("select at least one asset, or set all=true")
	}
	var assets []Asset
	if err := q.Find(&assets).Error; err != nil {
		return nil, err
	}
	if len(assets) == 0 {
		return nil, fmt.Errorf("no assets to scan in this job")
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(assets))
	for _, a := range assets {
		r := Record{URL: a.URL, Domain: a.Domain, Host: a.Host, IP: a.IP, Port: a.Port, Protocol: a.Protocol}
		tgt := r.ScanTarget()
		if tgt == "" {
			continue
		}
		key := strings.ToLower(tgt)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, tgt)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("selected assets have no URL, domain or IP to scan")
	}
	return out, nil
}

func (s *Service) ScanFromJob(jobID uint, req ScanFromJobRequest) ([]*node.ScanTask, error) {
	var job Job
	if err := s.DB.First(&job, jobID).Error; err != nil {
		return nil, fmt.Errorf("passive mapping job not found")
	}
	targets, err := s.ResolveTargets(jobID, req.AssetIDs, req.All)
	if err != nil {
		return nil, err
	}
	tr := req.TaskRequest
	tr.Targets = targets
	if strings.TrimSpace(tr.Name) == "" {
		tr.Name = "Scan from " + job.Name
	}
	if tr.ProjectID == nil {
		tr.ProjectID = job.ProjectID
	}
	if s.Pub == nil {
		return nil, fmt.Errorf("scan dispatcher is not available")
	}
	if tr.Slice || len(tr.NodeIDs) > 1 {
		tr.Slice = true
		tasks, err := s.Pub.CreateTaskSliced(&tr)
		if err != nil {
			return nil, err
		}
		return tasks, nil
	}
	task, err := s.Pub.CreateTask(&tr)
	if err != nil {
		return nil, err
	}
	return []*node.ScanTask{task}, nil
}

func (s *Service) vendorCount(ctx context.Context, creds Credentials, platform, query string) (CountResult, error) {
	switch platform {
	case PlatformFOFA:
		return (&fofaClient{http: s.HTTP, email: creds.FOFAEmail, key: creds.FOFAKey}).count(ctx, query)
	case PlatformHunter:
		return (&hunterClient{http: s.HTTP, key: creds.HunterKey}).count(ctx, query)
	case PlatformQuake:
		return (&quakeClient{http: s.HTTP, key: creds.QuakeKey}).count(ctx, query)
	default:
		return CountResult{}, fmt.Errorf("unknown platform %s", platform)
	}
}

func (s *Service) vendorPull(ctx context.Context, creds Credentials, platform, query string, want int, emit func([]Record) error) (int64, int, error) {
	switch platform {
	case PlatformFOFA:
		return (&fofaClient{http: s.HTTP, email: creds.FOFAEmail, key: creds.FOFAKey}).pull(ctx, query, want, emit)
	case PlatformHunter:
		return (&hunterClient{http: s.HTTP, key: creds.HunterKey}).pull(ctx, query, want, emit)
	case PlatformQuake:
		return (&quakeClient{http: s.HTTP, key: creds.QuakeKey}).pull(ctx, query, want, emit)
	default:
		return 0, 0, fmt.Errorf("unknown platform %s", platform)
	}
}

func normalizeQueries(in []PlatformQuery) ([]PlatformQuery, error) {
	if len(in) == 0 {
		return nil, fmt.Errorf("select at least one platform")
	}
	seen := map[string]struct{}{}
	var out []PlatformQuery
	for _, pq := range in {
		p := strings.ToLower(strings.TrimSpace(pq.Platform))
		if p == "夸克" {
			p = PlatformQuake
		}
		if p == "鹰图" {
			p = PlatformHunter
		}
		if p != PlatformFOFA && p != PlatformHunter && p != PlatformQuake {
			return nil, fmt.Errorf("unknown platform %q (supported: fofa, hunter, quake)", pq.Platform)
		}
		q := strings.TrimSpace(pq.Query)
		if q == "" {
			return nil, fmt.Errorf("query syntax for %s is empty", p)
		}
		if _, ok := seen[p]; ok {
			return nil, fmt.Errorf("platform %s is listed more than once", p)
		}
		seen[p] = struct{}{}
		out = append(out, PlatformQuery{Platform: p, Query: q})
	}
	return out, nil
}
