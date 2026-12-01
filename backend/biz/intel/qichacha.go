package intel

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Qichacha open platform (https://openapi.qcc.com/dataApi/515 and /dataApi/642):
//
//	GET https://api.qichacha.com/<path>?key=<AppKey>&...
//	Token     (header, required)  MD5(key + Timespan + SecretKey), 32 upper-case hex
//	Timespan  (header, required)  Unix timestamp in seconds
//
// Every response is wrapped as {"Status":"200","Message":"查询成功","Result":...}.
// Status 201 means the query was valid but matched no record; it is not billed.
const (
	qccBase           = "https://api.qichacha.com"
	qccICPPath        = "/WebSiteV4/GetCompanyWebSite"
	qccEquityPath     = "/EquityThrough/GetEquityThrough"
	qccStatusOK       = "200"
	qccStatusNoRecord = "201"
	qccEquityMaxLevel = 4
	qccICPPageMax     = 50
)

type qccClient struct {
	http   HTTPDoer
	key    string
	secret string
	// base can be overridden by tests.
	base string
}

func newQCC(http HTTPDoer, key, secret string) *qccClient {
	return &qccClient{http: http, key: key, secret: secret, base: qccBase}
}

func (c *qccClient) Name() string { return ProviderQCC }

// sign returns the Timespan and the Token header value for one request.
func (c *qccClient) sign(now time.Time) (string, string) {
	ts := strconv.FormatInt(now.Unix(), 10)
	sum := md5.Sum([]byte(c.key + ts + c.secret))
	return ts, strings.ToUpper(hex.EncodeToString(sum[:]))
}

func (c *qccClient) get(ctx context.Context, path string, params url.Values) (int, map[string]any, error) {
	if params == nil {
		params = url.Values{}
	}
	params.Set("key", c.key)
	ts, token := c.sign(time.Now())
	status, body, err := fetchJSON(ctx, c.http, c.base+path+"?"+params.Encode(), map[string]string{
		"Token":    token,
		"Timespan": ts,
	})
	if err != nil {
		return 0, nil, &ProviderError{Provider: ProviderQCC, Message: err.Error()}
	}
	var env struct {
		Status  string          `json:"Status"`
		Message string          `json:"Message"`
		Result  json.RawMessage `json:"Result"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return status, nil, &ProviderError{Provider: ProviderQCC, Status: status, Message: "invalid JSON from Qichacha"}
	}
	m := map[string]any{"Status": env.Status, "Message": env.Message}
	if len(env.Result) > 0 {
		var r any
		if err := json.Unmarshal(env.Result, &r); err == nil {
			m["Result"] = r
		}
	}
	return status, m, nil
}

// check turns a non-OK status into an error. It reports (noRecord, err).
func (c *qccClient) check(status int, env map[string]any) (bool, error) {
	st, msg := str(env["Status"]), strings.TrimSpace(str(env["Message"]))
	switch st {
	case qccStatusOK:
		return false, nil
	case qccStatusNoRecord:
		return true, nil
	}
	if st == "" {
		if status >= 400 {
			return false, &ProviderError{Provider: ProviderQCC, Status: status, Message: "HTTP error"}
		}
		return false, &ProviderError{Provider: ProviderQCC, Status: status, Message: "unexpected response"}
	}
	if st == "101" || strings.Contains(msg, "权限") || strings.Contains(msg, "Token") || strings.Contains(msg, "token") {
		msg = "credentials rejected by Qichacha (" + msg + ")"
	}
	return false, &ProviderError{Provider: ProviderQCC, Status: status, Code: st, Message: redact(msg)}
}

func (c *qccClient) icpRecords(v any) ([]ICPRecord, string) {
	rows := asMaps(v)
	out := make([]ICPRecord, 0, len(rows))
	company := ""
	for _, m := range rows {
		rec := ICPRecord{
			LicenseNo:   pick(m, "BeiAn", "IcpLicenseNo", "IcpNo"),
			Domain:      strings.ToLower(pick(m, "YuMing", "Domain", "IcpDomain")),
			SiteName:    pick(m, "Title", "WebName", "IcpWebName"),
			SiteURL:     pick(m, "HomeSite", "WebSite", "WebsiteUrl"),
			Owner:       pick(m, "CompanyName", "IcpOwner", "Owner"),
			Nature:      pick(m, "TypeName", "IcpType", "Nature"),
			PublishDate: pick(m, "SDate", "IcpCheckDate", "PublishDate"),
			Status:      pick(m, "Status"),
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

func (c *qccClient) ICPByCompany(ctx context.Context, company string) ([]ICPRecord, string, error) {
	if strings.TrimSpace(c.key) == "" || strings.TrimSpace(c.secret) == "" {
		return nil, "", ErrNotConfigured
	}
	params := url.Values{}
	params.Set("searchKey", company)
	params.Set("pageIndex", "1")
	params.Set("pageSize", strconv.Itoa(qccICPPageMax))
	status, env, err := c.get(ctx, qccICPPath, params)
	if err != nil {
		return nil, "", err
	}
	if noRecord, err := c.check(status, env); noRecord || err != nil {
		return []ICPRecord{}, "", err
	}
	recs, owner := c.icpRecords(env["Result"])
	return recs, owner, nil
}

// ICPByDomain is not offered by the Qichacha open platform (备案网站查询 only
// accepts a company name or credit code), so the caller gets a clear hint.
func (c *qccClient) ICPByDomain(ctx context.Context, domain string) ([]ICPRecord, string, error) {
	return nil, "", ErrUnsupported
}

func (c *qccClient) Equity(ctx context.Context, company string, level int) (*EquityResult, error) {
	if strings.TrimSpace(c.key) == "" || strings.TrimSpace(c.secret) == "" {
		return nil, ErrNotConfigured
	}
	if level <= 0 || level > qccEquityMaxLevel {
		level = qccEquityMaxLevel
	}
	params := url.Values{}
	params.Set("keyWord", company)
	params.Set("level", strconv.Itoa(level))
	status, env, err := c.get(ctx, qccEquityPath, params)
	if err != nil {
		return nil, err
	}
	if noRecord, err := c.check(status, env); noRecord || err != nil {
		if noRecord {
			return &EquityResult{Provider: ProviderQCC, Keyword: company, Direction: "down",
				Root: &EquityNode{Name: company, Level: 0}, Nodes: []EquityNode{{Name: company, Level: 0}}, Edges: []EquityEdge{}}, nil
		}
		return nil, err
	}
	m, _ := env["Result"].(map[string]any)
	if m == nil {
		return nil, &ProviderError{Provider: ProviderQCC, Status: status, Message: "unexpected response"}
	}
	root := qccNode(m, 0)
	if root.Name == "" {
		root.Name = company
	}
	res := &EquityResult{Provider: ProviderQCC, Keyword: company, Direction: "down", Root: root}
	flatten(root, res, "qcc:")
	return res, nil
}

// qccNode converts a GetEquityThrough node (Name, Children, FundedRatio, ...).
func qccNode(m map[string]any, level int) *EquityNode {
	n := &EquityNode{
		KeyNo:    pick(m, "KeyNo"),
		Name:     pick(m, "Name", "CompanyName"),
		Percent:  formatPercent(pick(m, "FundedRatio", "StockPercent", "Percent")),
		Actual:   formatPercent(pick(m, "InParentActualRadio", "TotalStockPercent")),
		Capital:  pick(m, "ShouldCapi", "RegCapital"),
		Status:   pick(m, "ShortStatus", "CorpStatus", "Status"),
		Level:    level,
		Category: pick(m, "Category"),
	}
	for _, ch := range asMaps(m["Children"]) {
		n.Children = append(n.Children, qccNode(ch, level+1))
	}
	return n
}

// flatten assigns stable node keys and produces the node/edge lists the UI renders.
func flatten(root *EquityNode, res *EquityResult, prefix string) {
	res.Nodes = make([]EquityNode, 0, 16)
	res.Edges = make([]EquityEdge, 0, 16)
	res.Depth = 0
	seen := map[string]bool{}
	var idOf func(n *EquityNode, parent string) string
	idOf = func(n *EquityNode, parent string) string {
		key := n.KeyNo
		if key == "" {
			key = n.Name
		}
		id := prefix + key
		if seen[id] {
			// The same company can appear twice in one tree; keep both nodes.
			id = prefix + key + "@" + strconv.Itoa(len(res.Nodes))
		}
		seen[id] = true
		n.ID = id
		res.Nodes = append(res.Nodes, EquityNode{
			ID: id, KeyNo: n.KeyNo, Name: n.Name, Percent: n.Percent, Actual: n.Actual, Capital: n.Capital,
			Status: n.Status, Level: n.Level, Category: n.Category,
		})
		if parent != "" {
			res.Edges = append(res.Edges, EquityEdge{From: parent, To: id, Percent: n.Percent})
		}
		if n.Level > res.Depth {
			res.Depth = n.Level
		}
		for _, ch := range n.Children {
			idOf(ch, id)
		}
		return id
	}
	idOf(root, "")
	res.NodeCount = len(res.Nodes)
}

// asMaps coerces a JSON array (or a single object) into a slice of objects.
func asMaps(v any) []map[string]any {
	switch t := v.(type) {
	case []any:
		out := make([]map[string]any, 0, len(t))
		for _, it := range t {
			if m, ok := it.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	case map[string]any:
		return []map[string]any{t}
	}
	return nil
}

func (c *qccClient) TestAuth(ctx context.Context) error {
	if strings.TrimSpace(c.key) == "" || strings.TrimSpace(c.secret) == "" {
		return ErrNotConfigured
	}
	// A keyword that cannot match a company exercises auth without a billed hit.
	params := url.Values{}
	params.Set("searchKey", "NextAssets连通性测试不存在企业")
	params.Set("pageIndex", "1")
	params.Set("pageSize", "1")
	status, env, err := c.get(ctx, qccICPPath, params)
	if err != nil {
		return err
	}
	_, err = c.check(status, env)
	return err
}
