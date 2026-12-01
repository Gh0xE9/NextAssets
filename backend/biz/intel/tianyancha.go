package intel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Tianyancha open platform (https://open.tianyancha.com):
//
//	GET https://open.api.tianyancha.com/<path>?keyword=...
//	Authorization  (header, required)  "token " + AppKey
//
// Every response is wrapped as {"error_code":0,"reason":"ok","result":...}.
// Field names follow the public SDK definitions (services/open/ipr/icp/3.0 for
// 网站备案 and services/v4/open/companyholding for 实际控制权); confirm them in the
// console's own interface page once a token has been issued.
const (
	tycBase           = "https://open.api.tianyancha.com"
	tycICPCompanyPath = "/services/open/ipr/icp/3.0"
	tycICPDomainPath  = "/services/open/icp/icp/2.0"
	tycEquityPath     = "/services/v4/open/companyholding"
	tycPageSize       = 20
)

type tycClient struct {
	http  HTTPDoer
	token string
	base  string
}

func newTYC(http HTTPDoer, token string) *tycClient {
	return &tycClient{http: http, token: token, base: tycBase}
}

func (c *tycClient) Name() string { return ProviderTYC }

func (c *tycClient) ready() bool { return strings.TrimSpace(c.token) != "" }

func (c *tycClient) get(ctx context.Context, path string, params url.Values) (map[string]any, error) {
	if params == nil {
		params = url.Values{}
	}
	status, body, err := fetchJSON(ctx, c.http, c.base+path+"?"+params.Encode(), map[string]string{
		"Authorization": "token " + c.token,
	})
	if err != nil {
		return nil, &ProviderError{Provider: ProviderTYC, Message: err.Error()}
	}
	var env struct {
		ErrorCode any             `json:"error_code"`
		Reason    string          `json:"reason"`
		Result    json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, &ProviderError{Provider: ProviderTYC, Status: status, Message: "invalid JSON from Tianyancha"}
	}
	if code := str(env.ErrorCode); code != "" && code != "0" {
		return nil, &ProviderError{Provider: ProviderTYC, Status: status, Code: code, Message: redact(strings.TrimSpace(env.Reason))}
	}
	var r any
	if len(env.Result) > 0 {
		if err := json.Unmarshal(env.Result, &r); err != nil {
			return nil, &ProviderError{Provider: ProviderTYC, Status: status, Message: "invalid result from Tianyancha"}
		}
	}
	if m, ok := r.(map[string]any); ok {
		return m, nil
	}
	return map[string]any{"items": r}, nil
}

func (c *tycClient) icpRecords(result map[string]any) ([]ICPRecord, string) {
	rows := asMaps(result["items"])
	if len(rows) == 0 {
		rows = asMaps(result["data"])
	}
	out := make([]ICPRecord, 0, len(rows))
	company := ""
	for _, m := range rows {
		rec := ICPRecord{
			LicenseNo:   pick(m, "icpNumber", "icpLicence", "license"),
			Domain:      strings.ToLower(pick(m, "domain", "domains")),
			SiteName:    pick(m, "webSiteName", "websiteName", "webName"),
			SiteURL:     pick(m, "webSiteHome", "websiteHome", "home"),
			Owner:       pick(m, "mainLicence", "mainLicense", "companyName"),
			Nature:      pick(m, "caseType", "nature"),
			PublishDate: pick(m, "publishDate", "approveDate", "auditDate"),
		}
		if rec.Owner != "" && company == "" {
			company = rec.Owner
		}
		if rec.Domain == "" && rec.LicenseNo == "" && rec.SiteName == "" {
			continue
		}
		out = append(out, rec)
	}
	return out, company
}

func (c *tycClient) ICPByCompany(ctx context.Context, company string) ([]ICPRecord, string, error) {
	if !c.ready() {
		return nil, "", ErrNotConfigured
	}
	params := url.Values{}
	params.Set("keyword", company)
	params.Set("pageNum", "1")
	params.Set("pageSize", strconv.Itoa(tycPageSize))
	result, err := c.get(ctx, tycICPCompanyPath, params)
	if err != nil {
		return nil, "", err
	}
	recs, owner := c.icpRecords(result)
	return recs, owner, nil
}

func (c *tycClient) ICPByDomain(ctx context.Context, domain string) ([]ICPRecord, string, error) {
	if !c.ready() {
		return nil, "", ErrNotConfigured
	}
	params := url.Values{}
	params.Set("domain", domain)
	params.Set("pageNum", "1")
	params.Set("pageSize", strconv.Itoa(tycPageSize))
	result, err := c.get(ctx, tycICPDomainPath, params)
	if err != nil {
		var pe *ProviderError
		if errors.As(err, &pe) && (pe.Code == "300000" || pe.Code == "300001" || pe.Code == "300002") {
			// Unknown path or parameter: this account cannot use the domain lookup.
			return nil, "", fmt.Errorf("%w: Tianyancha rejected the domain lookup (%s)", ErrUnsupported, pe.Message)
		}
		return nil, "", err
	}
	recs, owner := c.icpRecords(result)
	return recs, owner, nil
}

func (c *tycClient) Equity(ctx context.Context, company string, level int) (*EquityResult, error) {
	if !c.ready() {
		return nil, ErrNotConfigured
	}
	params := url.Values{}
	params.Set("keyword", company)
	params.Set("pageNum", "1")
	params.Set("pageSize", strconv.Itoa(tycPageSize))
	result, err := c.get(ctx, tycEquityPath, params)
	if err != nil {
		return nil, err
	}
	root := &EquityNode{Name: company, Level: 0}
	for _, item := range asMaps(result["items"]) {
		// Each item is a company that holds the queried company, with the
		// investment chains (chainList) leading to it.
		itemChains := chains(item["chainList"])
		if len(itemChains) == 0 {
			// No chain: the item is a direct holder.
			root.Children = append(root.Children, &EquityNode{
				KeyNo:   pick(item, "cid"),
				Name:    pick(item, "name", "alias"),
				Percent: formatPercent(pick(item, "percent")),
				Capital: pick(item, "regCapital"),
				Status:  pick(item, "regStatus"),
				Level:   1,
			})
			continue
		}
		for _, chain := range itemChains {
			nodes, labels := chainSteps(chain)
			if len(nodes) == 0 {
				nodes = []string{pick(item, "name", "alias")}
				labels = []string{formatPercent(pick(item, "percent"))}
			}
			parent := root
			for i, name := range nodes {
				if name == "" {
					continue
				}
				child := &EquityNode{
					KeyNo:   pick(item, "cid"),
					Name:    name,
					Percent: labels[i],
					Actual:  formatPercent(pick(item, "percent")),
					Capital: pick(item, "regCapital"),
					Status:  pick(item, "regStatus"),
					Level:   parent.Level + 1,
				}
				parent.Children = append(parent.Children, child)
				parent = child
			}
		}
	}
	res := &EquityResult{Provider: ProviderTYC, Keyword: company, Direction: "up", Root: root}
	flatten(root, res, "tyc:")
	return res, nil
}

// chains returns each investment chain of one companyholding item.
func chains(v any) [][]any {
	switch t := v.(type) {
	case []any:
		out := make([][]any, 0, len(t))
		for _, it := range t {
			if steps, ok := it.([]any); ok {
				out = append(out, steps)
			}
		}
		return out
	}
	return nil
}

// chainSteps splits a chain into company names and the holding percent that
// precedes each of them. Steps alternate {"type":"company"|"percent","value":...}.
func chainSteps(steps []any) ([]string, []string) {
	var names, labels []string
	for _, s := range steps {
		m, ok := s.(map[string]any)
		if !ok {
			continue
		}
		typ := strings.ToLower(str(m["type"]))
		val := str(m["value"])
		switch {
		case typ == "company" || typ == "human" || typ == "":
			names = append(names, val)
			labels = append(labels, "")
		case typ == "percent" && len(labels) > 0:
			labels[len(labels)-1] = formatPercent(val)
		}
	}
	return names, labels
}

func (c *tycClient) TestAuth(ctx context.Context) error {
	if !c.ready() {
		return ErrNotConfigured
	}
	params := url.Values{}
	params.Set("keyword", "NextAssets连通性测试不存在企业")
	params.Set("pageNum", "1")
	params.Set("pageSize", "1")
	_, err := c.get(ctx, tycEquityPath, params)
	return err
}
