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

// Official Hunter (鹰图) API, documented at
// https://hunter.qianxin.com/home/helpCenter (OpenAPI search):
//
//	GET https://hunter.qianxin.com/openApi/search
//	  api-key     (required)  personal API key
//	  search      (required)  RFC 4648 Base64URL of the query syntax
//	  page        (required)  page number, starting at 1
//	  page_size   (required)  page size; official documented values are 10, 20, 50, 100
//	  is_web      (optional)  1 = web only, 2 = non-web, 3 = all
//	  start_time  (optional)  YYYY-MM-DD or "YYYY-MM-DD HH:MM:SS"
//	  end_time    (optional)  same format
//	  status_code (optional)  comma-separated HTTP codes
//	  fields      (optional)  subset of return fields
//
// Successful body: { "code": 200, "msg": "success", "data": { "total": N, "arr": [...],
// "consume_quota": "...", "rest_quota": "..." } }.
// The live help centre may require a login (HTTP 403 from this environment);
// the request shape above is the official OpenAPI documented on that page.

const hunterSearchURL = "https://hunter.qianxin.com/openApi/search"

type hunterClient struct {
	http HTTPDoer
	key  string
}

func hunterPageSize(n int) int {
	for _, v := range []int{10, 20, 50, 100} {
		if n <= v {
			return v
		}
	}
	return 100
}

func (c *hunterClient) count(ctx context.Context, query string) (CountResult, error) {
	res := CountResult{Platform: PlatformHunter, Query: query}
	page, quota, err := c.search(ctx, query, 1, 10)
	if err != nil {
		return res, err
	}
	res.Total = page.Total
	res.Quota = quota
	if len(page.Records) > SampleSize {
		page.Records = page.Records[:SampleSize]
	}
	res.Sample = page.Records
	return res, nil
}

func (c *hunterClient) pull(ctx context.Context, query string, want int, emit func([]Record) error) (int64, int, error) {
	if want <= 0 {
		want = DefaultPull
	}
	if want > MaxPullSize {
		want = MaxPullSize
	}
	got := 0
	var total int64
	pageNo := 1
	for got < want {
		size := hunterPageSize(want - got)
		if size > want-got && want-got <= 10 {
			size = 10
		}
		page, _, err := c.search(ctx, query, pageNo, size)
		if err != nil {
			return total, got, err
		}
		if total == 0 {
			total = page.Total
		}
		if len(page.Records) == 0 {
			break
		}
		recs := page.Records
		if len(recs) > want-got {
			recs = recs[:want-got]
		}
		if err := emit(recs); err != nil {
			return total, got, err
		}
		got += len(recs)
		if int64(got) >= total && total > 0 {
			break
		}
		if len(page.Records) == 0 {
			break
		}
		pageNo++
		// Official guidance and typical account limits expect a short pause between pages.
		if err := sleep(ctx, 200*time.Millisecond); err != nil {
			return total, got, err
		}
	}
	return total, got, nil
}

func (c *hunterClient) search(ctx context.Context, query string, page, pageSize int) (PullPage, string, error) {
	if strings.TrimSpace(c.key) == "" {
		return PullPage{}, "", &VendorError{Platform: PlatformHunter, Message: "API key is not configured (Settings → Passive mapping → Hunter key)"}
	}
	if strings.TrimSpace(query) == "" {
		return PullPage{}, "", &VendorError{Platform: PlatformHunter, Message: "query syntax is empty"}
	}
	if page < 1 {
		page = 1
	}
	pageSize = hunterPageSize(pageSize)
	q := url.Values{}
	q.Set("api-key", c.key)
	// RFC 4648 base64url, official "search" parameter.
	q.Set("search", base64.RawURLEncoding.EncodeToString([]byte(query)))
	q.Set("page", strconv.Itoa(page))
	q.Set("page_size", strconv.Itoa(pageSize))
	q.Set("is_web", "3")
	end := time.Now()
	start := end.AddDate(-1, 0, 0)
	q.Set("start_time", start.Format("2006-01-02"))
	q.Set("end_time", end.Format("2006-01-02"))

	status, body, err := doJSON(ctx, c.http, "GET", hunterSearchURL+"?"+q.Encode(), nil, nil)
	if err != nil {
		return PullPage{}, "", &VendorError{Platform: PlatformHunter, Message: err.Error()}
	}
	var resp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			Total        int64            `json:"total"`
			Arr          []map[string]any `json:"arr"`
			ConsumeQuota string           `json:"consume_quota"`
			RestQuota    string           `json:"rest_quota"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return PullPage{}, "", &VendorError{Platform: PlatformHunter, Status: status, Message: "invalid JSON from Hunter"}
	}
	if status >= 400 || (resp.Code != 0 && resp.Code != 200) {
		msg := strings.TrimSpace(resp.Msg)
		if msg == "" {
			msg = strings.TrimSpace(string(body))
		}
		return PullPage{}, "", &VendorError{Platform: PlatformHunter, Status: status, Message: redact(msg)}
	}
	out := make([]Record, 0, len(resp.Data.Arr))
	for _, m := range resp.Data.Arr {
		rec := Record{
			Platform: PlatformHunter,
			IP:       asString(m["ip"]),
			Port:     asInt(m["port"]),
			Host:     firstNonEmpty(asString(m["domain"]), asString(m["ip"])),
			Domain:   asString(m["domain"]),
			URL:      asString(m["url"]),
			Title:    firstNonEmpty(asString(m["web_title"]), asString(m["title"])),
			Protocol: firstNonEmpty(asString(m["protocol"]), asString(m["base_protocol"])),
			Country:  asString(m["country"]),
			City:     asString(m["city"]),
			Org:      firstNonEmpty(asString(m["company"]), asString(m["as_org"])),
			Server:   asString(m["isp"]),
		}
		if rec.URL == "" {
			rec.URL = guessURL(rec.Protocol, rec.Domain, rec.IP, rec.Port)
		}
		if raw, err := json.Marshal(m); err == nil {
			rec.RawJSON = string(raw)
		}
		if rec.DedupKey() == "" {
			continue
		}
		out = append(out, rec)
	}
	quota := strings.TrimSpace(strings.TrimSpace(resp.Data.RestQuota))
	if resp.Data.ConsumeQuota != "" {
		if quota != "" {
			quota = resp.Data.ConsumeQuota + "; " + quota
		} else {
			quota = resp.Data.ConsumeQuota
		}
	}
	hasMore := int64(page*pageSize) < resp.Data.Total && len(out) > 0
	return PullPage{Records: out, Total: resp.Data.Total, HasMore: hasMore}, quota, nil
}
