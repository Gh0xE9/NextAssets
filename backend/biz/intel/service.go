package intel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"gorm.io/gorm"
)

// Service runs enterprise-intel lookups against the configured provider,
// caches paid responses, and records who triggered each billed call.
type Service struct {
	DB   *gorm.DB
	HTTP HTTPDoer

	// Base URL overrides for tests; empty means the vendor's public endpoint.
	qccBase string
	tycBase string
}

func NewService(db *gorm.DB) *Service { return &Service{DB: db} }

// SetBaseURLs points the vendor clients at test doubles.
func (s *Service) SetBaseURLs(qcc, tyc string) {
	s.qccBase, s.tycBase = qcc, tyc
}

// UnsupportedError explains that the selected provider cannot serve this
// lookup. It still matches errors.Is(err, ErrUnsupported).
type UnsupportedError struct {
	Provider string
	Message  string
}

func (e *UnsupportedError) Error() string { return e.Message }
func (e *UnsupportedError) Unwrap() error { return ErrUnsupported }

// Actor is the signed-in user that triggered a lookup.
type Actor struct {
	ID       uint
	Username string
}

type credentials struct {
	provider  string
	qccKey    string
	qccSecret string
	tycToken  string
}

func (s *Service) creds() credentials {
	get := func(k string) string { return node.GetSetting(s.DB, k) }
	p := strings.ToLower(strings.TrimSpace(get(SettingProvider)))
	if p != ProviderQCC && p != ProviderTYC {
		p = ProviderQCC
	}
	return credentials{
		provider:  p,
		qccKey:    strings.TrimSpace(get(SettingQCCKey)),
		qccSecret: strings.TrimSpace(get(SettingQCCSecretKey)),
		tycToken:  strings.TrimSpace(get(SettingTYCToken)),
	}
}

func configured(c credentials) bool {
	if c.provider == ProviderTYC {
		return c.tycToken != ""
	}
	return c.qccKey != "" && c.qccSecret != ""
}

func (s *Service) provider(c credentials) (Provider, error) {
	if !configured(c) {
		return nil, ErrNotConfigured
	}
	if c.provider == ProviderTYC {
		cl := newTYC(s.HTTP, c.tycToken)
		cl.base = s.tycBase
		return cl, nil
	}
	cl := newQCC(s.HTTP, c.qccKey, c.qccSecret)
	cl.base = s.qccBase
	return cl, nil
}

func (s *Service) Status() Status {
	c := s.creds()
	return Status{
		Provider:   c.provider,
		Configured: configured(c),
		Providers: map[string]bool{
			ProviderQCC: c.qccKey != "" && c.qccSecret != "",
			ProviderTYC: c.tycToken != "",
		},
	}
}

func (s *Service) ICP(ctx context.Context, keyword string, refresh bool, actor Actor) (*ICPResult, error) {
	kw := strings.TrimSpace(keyword)
	if kw == "" {
		return nil, fmt.Errorf("enter a company name or a domain")
	}
	var by string
	if d := NormalizeDomain(kw); d != "" {
		by, kw = "domain", d
	} else {
		by, kw = "company", NormalizeCompany(kw)
	}
	if len(kw) > 200 {
		return nil, fmt.Errorf("the keyword is too long")
	}
	c := s.creds()
	key := "icp|" + by + "|" + strings.ToLower(kw)

	if !refresh {
		if res := s.cachedICP(key, c.provider); res != nil {
			s.log(c.provider, "icp", kw, "cached", len(res.Records), "", actor, 0)
			return res, nil
		}
	}
	p, err := s.provider(c)
	if err != nil {
		return nil, err
	}
	start := time.Now()
	var records []ICPRecord
	var company string
	if by == "domain" {
		records, company, err = p.ICPByDomain(ctx, kw)
	} else {
		records, company, err = p.ICPByCompany(ctx, kw)
	}
	dur := time.Since(start).Milliseconds()
	if err != nil {
		s.log(c.provider, "icp", kw, "error", 0, err.Error(), actor, dur)
		if errors.Is(err, ErrUnsupported) {
			// One flat sentence so the console can translate it as a whole.
			return nil, &UnsupportedError{Provider: c.provider, Message: fmt.Sprintf(
				"%s files ICP records by company; enter the filing company name instead", providerLabel(c.provider))}
		}
		return nil, err
	}
	if records == nil {
		records = []ICPRecord{}
	}
	res := &ICPResult{
		Provider: c.provider, Keyword: kw, By: by, Company: company,
		Records: records, FetchedAt: time.Now(),
	}
	if company == "" && len(records) > 0 {
		res.Company = records[0].Owner
	}
	s.assetMatches(res)
	s.cache("icp", key, c.provider, res)
	s.log(c.provider, "icp", kw, "ok", len(records), "", actor, dur)
	return res, nil
}

// splitDomains expands a filed "domain" cell, which may list several hosts.
func splitDomains(v string) []string {
	out := make([]string, 0, 2)
	for _, part := range strings.FieldsFunc(v, func(r rune) bool {
		return r == ';' || r == ',' || r == '|' || r == '/' || r == ' ' || r == '\n' || r == '，' || r == '；'
	}) {
		if d := NormalizeDomain(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(part)), "www.")); d != "" {
			out = append(out, d)
		}
	}
	return out
}

func (s *Service) assetMatches(res *ICPResult) {
	if s.DB == nil || len(res.Records) == 0 {
		return
	}
	set := map[string]bool{}
	var want []string
	for _, r := range res.Records {
		for _, d := range splitDomains(r.Domain) {
			if d != "" && !set[d] {
				set[d] = true
				want = append(want, d)
			}
		}
	}
	if len(want) == 0 {
		return
	}
	var rows []struct {
		ID     int64
		IP     string
		Domain string
	}
	if err := s.DB.Model(&model.Asset{}).Select("id", "ip", "domain").
		Where("LOWER(domain) IN ?", want).Limit(1000).Find(&rows).Error; err != nil {
		return
	}
	res.AssetMatches = make([]AssetMatch, 0, len(rows))
	for _, r := range rows {
		res.AssetMatches = append(res.AssetMatches, AssetMatch{Domain: strings.ToLower(r.Domain), AssetID: r.ID, IP: r.IP})
	}
}

func (s *Service) Equity(ctx context.Context, company string, level int, refresh bool, actor Actor) (*EquityResult, error) {
	kw := NormalizeCompany(company)
	if kw == "" {
		return nil, fmt.Errorf("enter a company name")
	}
	if len(kw) > 200 {
		return nil, fmt.Errorf("the company name is too long")
	}
	if level < 1 {
		level = qccEquityMaxLevel
	}
	if level > qccEquityMaxLevel {
		level = qccEquityMaxLevel
	}
	c := s.creds()
	key := fmt.Sprintf("equity|%s|%d", strings.ToLower(kw), level)

	if !refresh {
		if res := s.cachedEquity(key, c.provider); res != nil {
			s.log(c.provider, "equity", kw, "cached", res.NodeCount, "", actor, 0)
			return res, nil
		}
	}
	p, err := s.provider(c)
	if err != nil {
		return nil, err
	}
	start := time.Now()
	res, err := p.Equity(ctx, kw, level)
	dur := time.Since(start).Milliseconds()
	if err != nil {
		s.log(c.provider, "equity", kw, "error", 0, err.Error(), actor, dur)
		return nil, err
	}
	res.FetchedAt = time.Now()
	if res.Nodes == nil {
		res.Nodes = []EquityNode{}
	}
	if res.Edges == nil {
		res.Edges = []EquityEdge{}
	}
	s.cache("equity", key, c.provider, res)
	s.log(c.provider, "equity", kw, "ok", res.NodeCount, "", actor, dur)
	return res, nil
}

// Test checks one provider's credentials with a keyword that cannot match a
// record, so the vendor validates auth without billing a successful query.
func (s *Service) Test(ctx context.Context, provider string) (*TestResult, error) {
	c := s.creds()
	if p := strings.ToLower(strings.TrimSpace(provider)); p == ProviderQCC || p == ProviderTYC {
		c.provider = p
	}
	if !configured(c) {
		return nil, ErrNotConfigured
	}
	start := time.Now()
	var authErr error
	if c.provider == ProviderTYC {
		cl := newTYC(s.HTTP, c.tycToken)
		cl.base = s.tycBase
		authErr = cl.TestAuth(ctx)
	} else {
		cl := newQCC(s.HTTP, c.qccKey, c.qccSecret)
		cl.base = s.qccBase
		authErr = cl.TestAuth(ctx)
	}
	latency := time.Since(start).Milliseconds()
	out := &TestResult{Provider: c.provider, Latency: latency}
	if authErr != nil {
		out.Message = authErr.Error()
		return out, nil
	}
	out.OK = true
	out.Message = fmt.Sprintf("%s accepted the credentials", providerLabel(c.provider))
	return out, nil
}

func providerLabel(p string) string {
	if p == ProviderTYC {
		return "Tianyancha"
	}
	return "Qichacha"
}

func (s *Service) cache(kind, key, provider string, v any) {
	if s.DB == nil {
		return
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return
	}
	now := time.Now()
	row := CacheEntry{Kind: kind, Key: key, Provider: provider, Data: string(raw), FetchedAt: now, ExpiresAt: now.Add(CacheTTL)}
	_ = s.DB.Where("kind = ? AND key = ? AND provider = ?", kind, key, provider).
		Assign(CacheEntry{Data: row.Data, FetchedAt: now, ExpiresAt: row.ExpiresAt}).
		FirstOrCreate(&row).Error
}

func (s *Service) loadCache(kind, key, provider string, out any) bool {
	if s.DB == nil {
		return false
	}
	var row CacheEntry
	if err := s.DB.Where("kind = ? AND key = ? AND provider = ? AND expires_at > ?", kind, key, provider, time.Now()).
		First(&row).Error; err != nil {
		return false
	}
	if err := json.Unmarshal([]byte(row.Data), out); err != nil {
		return false
	}
	return true
}

func (s *Service) cachedICP(key, provider string) *ICPResult {
	var res ICPResult
	if !s.loadCache("icp", key, provider, &res) {
		return nil
	}
	res.Cached = true
	res.Provider = provider
	res.AssetMatches = nil
	s.assetMatches(&res)
	return &res
}

func (s *Service) cachedEquity(key, provider string) *EquityResult {
	var res EquityResult
	if !s.loadCache("equity", key, provider, &res) {
		return nil
	}
	res.Cached = true
	res.Provider = provider
	return &res
}

func (s *Service) log(provider, kind, keyword, status string, count int, errMsg string, actor Actor, dur int64) {
	if s.DB == nil {
		return
	}
	if len(errMsg) > 1000 {
		errMsg = errMsg[:1000]
	}
	_ = s.DB.Create(&QueryLog{
		Kind: kind, Provider: provider, Keyword: keyword, Status: status, Count: count,
		Error: errMsg, UserID: actor.ID, Username: actor.Username, Duration: int(dur),
	}).Error
}

func (s *Service) History(limit, offset int) ([]QueryLog, int64, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	var total int64
	if err := s.DB.Model(&QueryLog{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []QueryLog
	err := s.DB.Order("id DESC").Offset(offset).Limit(limit).Find(&rows).Error
	return rows, total, err
}

func (s *Service) ClearHistory() error {
	if s.DB == nil {
		return nil
	}
	return s.DB.Where("1 = 1").Delete(&QueryLog{}).Error
}
