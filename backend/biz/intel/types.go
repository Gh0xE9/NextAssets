package intel

import "time"

// ICPRecord is one filed website, normalized across providers.
type ICPRecord struct {
	LicenseNo   string `json:"license_no"`
	Domain      string `json:"domain"`
	SiteName    string `json:"site_name"`
	SiteURL     string `json:"site_url,omitempty"`
	Owner       string `json:"owner"`
	Nature      string `json:"nature,omitempty"`
	PublishDate string `json:"publish_date,omitempty"`
	Status      string `json:"status,omitempty"`
}

// AssetMatch tells the console which filed domains are already in the
// asset center, so results can be compared with what is being scanned.
type AssetMatch struct {
	Domain  string `json:"domain"`
	AssetID int64  `json:"asset_id"`
	IP      string `json:"ip"`
}

type ICPResult struct {
	Provider     string       `json:"provider"`
	Keyword      string       `json:"keyword"`
	By           string       `json:"by"`
	Company      string       `json:"company"`
	Records      []ICPRecord  `json:"records"`
	AssetMatches []AssetMatch `json:"asset_matches"`
	Cached       bool         `json:"cached"`
	FetchedAt    time.Time    `json:"fetched_at"`
	Notice       string       `json:"notice,omitempty"`
}

// EquityNode is a company in the penetration tree. Children are only used
// on the root; Nodes/Edges on EquityResult carry the flattened form.
type EquityNode struct {
	ID       string        `json:"id,omitempty"`
	KeyNo    string        `json:"key_no,omitempty"`
	Name     string        `json:"name"`
	Percent  string        `json:"percent,omitempty"`
	Actual   string        `json:"actual,omitempty"`
	Capital  string        `json:"capital,omitempty"`
	Status   string        `json:"status,omitempty"`
	Level    int           `json:"level"`
	Category string        `json:"category,omitempty"`
	Children []*EquityNode `json:"children,omitempty"`
}

type EquityEdge struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Percent string `json:"percent,omitempty"`
}

type EquityResult struct {
	Provider  string       `json:"provider"`
	Keyword   string       `json:"keyword"`
	Direction string       `json:"direction"`
	Root      *EquityNode  `json:"root"`
	Nodes     []EquityNode `json:"nodes"`
	Edges     []EquityEdge `json:"edges"`
	NodeCount int          `json:"node_count"`
	Depth     int          `json:"depth"`
	Cached    bool         `json:"cached"`
	FetchedAt time.Time    `json:"fetched_at"`
	Notice    string       `json:"notice,omitempty"`
}

type Status struct {
	Provider   string          `json:"provider"`
	Configured bool            `json:"configured"`
	Providers  map[string]bool `json:"providers"`
}

type TestResult struct {
	Provider string `json:"provider"`
	OK       bool   `json:"ok"`
	Message  string `json:"message"`
	Latency  int64  `json:"latency_ms"`
}
