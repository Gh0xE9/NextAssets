package passive

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Official FOFA API (https://fofa.info/api and https://fofa.info/api/info):
//
//	GET https://fofa.info/api/v1/search/all
//	  key      (required)  personal API key; official identity parameter
//	  email    (optional)  kept for older official clients; current docs only require key
//	  qbase64  (required)  standard Base64 of the query syntax
//	  fields   (optional)  default host,ip,port
//	  page     (optional)  default 1
//	  size     (optional)  default 100, max 10_000 (smaller when cert/banner/body are requested)
//	  full     (optional)  false = last year, true = all history
//	  r_type   (optional)  json
//
// The response field "size" is the total number of matching assets.
// Continuous pagination is documented at GET /api/v1/search/next (next token).
// We use search/all for the count preview (one small page) and search/next when
// pulling more than one page, as official docs recommend for large retrieval.

const (
	fofaSearchURL = "https://fofa.info/api/v1/search/all"
	fofaNextURL   = "https://fofa.info/api/v1/search/next"
	fofaPageMax   = 100
)

// Free-tier fields only (no cert/banner/body) so the official size cap stays 10_000.
const fofaFields = "ip,port,protocol,host,domain,title,server,country,city,link,base_protocol,os,org,icp,status_code"

type fofaClient struct {
	http  HTTPDoer
	email string
	key   string
}

func (c *fofaClient) count(ctx context.Context, query string) (CountResult, error) {
	res := CountResult{Platform: PlatformFOFA, Query: query}
	page, err := c.search(ctx, query, 1, SampleSize, "")
	if err != nil {
		return res, err
	}
	res.Total = page.Total
	if len(page.Records) > SampleSize {
		page.Records = page.Records[:SampleSize]
	}
	res.Sample = page.Records
	return res, nil
}

func (c *fofaClient) pull(ctx context.Context, query string, want int, emit func([]Record) error) (int64, int, error) {
	if want <= 0 {
		want = DefaultPull
	}
	if want > MaxPullSize {
		want = MaxPullSize
	}
	got := 0
	var total int64
	next := ""
	pageNo := 1
	for got < want {
		size := fofaPageMax
		if want-got < size {
			size = want - got
			if size < 1 {
				size = 1
			}
		}
		var page PullPage
		var err error
		if next == "" && pageNo == 1 {
			page, err = c.search(ctx, query, 1, size, "")
			next = page.Next
		} else if next != "" {
			page, err = c.search(ctx, query, 0, size, next)
			next = page.Next
		} else {
			pageNo++
			page, err = c.search(ctx, query, pageNo, size, "")
		}
		if err != nil {
			return total, got, err
		}
		if total == 0 {
			total = page.Total
		}
		if len(page.Records) == 0 {
			break
		}
		if len(page.Records) > want-got {
			page.Records = page.Records[:want-got]
		}
		if err := emit(page.Records); err != nil {
			return total, got, err
		}
		got += len(page.Records)
		if int64(got) >= total && total > 0 {
			break
		}
		if len(page.Records) == 0 {
			break
		}
		if !page.HasMore && next == "" {
			break
		}
		if err := sleep(ctx, 200*time.Millisecond); err != nil {
			return total, got, err
		}
	}
	return total, got, nil
}

func (c *fofaClient) search(ctx context.Context, query string, page, size int, next string) (PullPage, error) {
	if strings.TrimSpace(c.key) == "" {
		return PullPage{}, &VendorError{Platform: PlatformFOFA, Message: "API key is not configured (Settings → Passive mapping → FOFA key)"}
	}
	if strings.TrimSpace(query) == "" {
		return PullPage{}, &VendorError{Platform: PlatformFOFA, Message: "query syntax is empty"}
	}
	if size <= 0 {
		size = 10
	}
	endpoint := fofaSearchURL
	q := url.Values{}
	q.Set("key", c.key)
	if strings.TrimSpace(c.email) != "" {
		q.Set("email", c.email)
	}
	q.Set("qbase64", base64.StdEncoding.EncodeToString([]byte(query)))
	q.Set("fields", fofaFields)
	q.Set("size", strconv.Itoa(size))
	q.Set("full", "false")
	q.Set("r_type", "json")
	if next != "" {
		endpoint = fofaNextURL
		q.Set("next", next)
	} else if page > 0 {
		q.Set("page", strconv.Itoa(page))
	}
	status, body, err := doJSON(ctx, c.http, "GET", endpoint+"?"+q.Encode(), nil, nil)
	if err != nil {
		return PullPage{}, &VendorError{Platform: PlatformFOFA, Message: err.Error()}
	}
	var resp struct {
		Error   any             `json:"error"`
		Errmsg  string          `json:"errmsg"`
		Message string          `json:"message"`
		Size    int64           `json:"size"`
		Page    int             `json:"page"`
		Next    string          `json:"next"`
		Query   string          `json:"query"`
		Results [][]interface{} `json:"results"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return PullPage{}, &VendorError{Platform: PlatformFOFA, Status: status, Message: "invalid JSON from FOFA"}
	}
	errFlag := false
	switch v := resp.Error.(type) {
	case bool:
		errFlag = v
	case string:
		errFlag = v != "" && v != "false" && v != "0"
	}
	if status >= 400 || errFlag {
		msg := strings.TrimSpace(resp.Errmsg)
		if msg == "" {
			msg = strings.TrimSpace(resp.Message)
		}
		if msg == "" {
			msg = strings.TrimSpace(string(body))
		}
		return PullPage{}, &VendorError{Platform: PlatformFOFA, Status: status, Message: redact(msg)}
	}
	fields := strings.Split(fofaFields, ",")
	out := make([]Record, 0, len(resp.Results))
	for _, row := range resp.Results {
		m := map[string]string{}
		for i, name := range fields {
			if i < len(row) {
				m[name] = asString(row[i])
			}
		}
		rec := Record{
			Platform: PlatformFOFA,
			IP:       m["ip"],
			Port:     asInt(m["port"]),
			Host:     m["host"],
			Domain:   m["domain"],
			Title:    m["title"],
			Protocol: firstNonEmpty(m["protocol"], m["base_protocol"]),
			Country:  m["country"],
			City:     m["city"],
			Server:   m["server"],
			Org:      m["org"],
			URL:      firstNonEmpty(m["link"], m["host"]),
		}
		if rec.URL != "" && !strings.HasPrefix(rec.URL, "http://") && !strings.HasPrefix(rec.URL, "https://") {
			rec.URL = guessURL(rec.Protocol, rec.URL, rec.IP, rec.Port)
		}
		if rec.URL == "" {
			rec.URL = guessURL(rec.Protocol, rec.Host, rec.IP, rec.Port)
		}
		if raw, err := json.Marshal(m); err == nil {
			rec.RawJSON = string(raw)
		}
		if rec.DedupKey() == "" {
			continue
		}
		out = append(out, rec)
	}
	hasMore := len(out) >= size || resp.Next != ""
	return PullPage{Records: out, Total: resp.Size, Next: resp.Next, HasMore: hasMore}, nil
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

