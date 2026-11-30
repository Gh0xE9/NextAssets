package passive

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

// Official 360 Quake API, as documented by the official CLI
// (https://github.com/360quake/quake_rs, BASE_URL https://quake.360.net)
// and official request examples in https://github.com/360quake/quake_go:
//
//	POST https://quake.360.net/api/v3/search/quake_service
//	Header: X-QuakeToken: <API key from the Quake personal centre>
//	        Content-Type: application/json
//	Body:   { "query": "...", "start": 0, "size": 10,
//	          "ignore_cache": false, "latest": true,
//	          "start_time": "...", "end_time": "..." }
//
// Official CLI: size defaults to 10 and is at most 100; start is an offset.
// Success: { "code": 0, "data": [...], "meta": { "pagination": { "count": N, "total": M } } }.
// There is no separate official count endpoint; total comes from this search response.
// Deeper pagination uses POST /api/v3/scroll/quake_service with pagination_id;
// this client uses the search interface with start/size, which is the documented
// real-time query used for ordinary pulls.

const (
	quakeSearchURL = "https://quake.360.net/api/v3/search/quake_service"
	quakePageMax   = 100
)

type quakeClient struct {
	http HTTPDoer
	key  string
}

func (c *quakeClient) count(ctx context.Context, query string) (CountResult, error) {
	res := CountResult{Platform: PlatformQuake, Query: query}
	page, err := c.search(ctx, query, 0, SampleSize)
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

func (c *quakeClient) pull(ctx context.Context, query string, want int, emit func([]Record) error) (int64, int, error) {
	if want <= 0 {
		want = DefaultPull
	}
	if want > MaxPullSize {
		want = MaxPullSize
	}
	got := 0
	var total int64
	start := 0
	for got < want {
		size := quakePageMax
		if want-got < size {
			size = want - got
		}
		if size < 1 {
			size = 1
		}
		page, err := c.search(ctx, query, start, size)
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
		start += len(page.Records)
		if err := sleep(ctx, 200*time.Millisecond); err != nil {
			return total, got, err
		}
	}
	return total, got, nil
}

func (c *quakeClient) search(ctx context.Context, query string, start, size int) (PullPage, error) {
	if strings.TrimSpace(c.key) == "" {
		return PullPage{}, &VendorError{Platform: PlatformQuake, Message: "API key is not configured (Settings → Passive mapping → Quake key)"}
	}
	if strings.TrimSpace(query) == "" {
		return PullPage{}, &VendorError{Platform: PlatformQuake, Message: "query syntax is empty"}
	}
	if size <= 0 {
		size = 10
	}
	if size > quakePageMax {
		size = quakePageMax
	}
	if start < 0 {
		start = 0
	}
	body := map[string]any{
		"query":        query,
		"start":        start,
		"size":         size,
		"ignore_cache": false,
		"latest":       true,
	}
	headers := map[string]string{"X-QuakeToken": c.key}
	status, raw, err := doJSON(ctx, c.http, "POST", quakeSearchURL, headers, body)
	if err != nil {
		return PullPage{}, &VendorError{Platform: PlatformQuake, Message: err.Error()}
	}
	var resp struct {
		Code    any    `json:"code"`
		Message string `json:"message"`
		Data    []any  `json:"data"`
		Meta    struct {
			Pagination struct {
				Count int64 `json:"count"`
				Total int64 `json:"total"`
			} `json:"pagination"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return PullPage{}, &VendorError{Platform: PlatformQuake, Status: status, Message: "invalid JSON from Quake"}
	}
	codeOK := false
	switch v := resp.Code.(type) {
	case float64:
		codeOK = v == 0
	case int:
		codeOK = v == 0
	case string:
		codeOK = v == "0"
	}
	if status >= 400 || !codeOK {
		msg := strings.TrimSpace(resp.Message)
		if msg == "" {
			msg = strings.TrimSpace(string(raw))
		}
		return PullPage{}, &VendorError{Platform: PlatformQuake, Status: status, Message: redact(msg)}
	}
	out := make([]Record, 0, len(resp.Data))
	for _, item := range resp.Data {
		m, _ := item.(map[string]any)
		if m == nil {
			continue
		}
		rec := quakeRecord(m)
		if rec.DedupKey() == "" {
			continue
		}
		out = append(out, rec)
	}
	hasMore := int64(start+size) < resp.Meta.Pagination.Total && len(out) > 0
	return PullPage{Records: out, Total: resp.Meta.Pagination.Total, HasMore: hasMore}, nil
}

func quakeRecord(m map[string]any) Record {
	svc, _ := m["service"].(map[string]any)
	httpSvc, _ := mapAny(svc, "http")
	loc, _ := m["location"].(map[string]any)
	rec := Record{
		Platform: PlatformQuake,
		IP:       asString(m["ip"]),
		Port:     asInt(m["port"]),
		Host:     firstNonEmpty(asString(m["hostname"]), asString(mapVal(httpSvc, "host")), asString(m["domain"])),
		Domain:   firstNonEmpty(asString(m["domain"]), asString(mapVal(httpSvc, "host"))),
		Title:    firstNonEmpty(asString(mapVal(httpSvc, "title")), asString(m["title"])),
		Protocol: firstNonEmpty(asString(mapVal(svc, "name")), asString(m["protocol"]), asString(m["transport"])),
		Country:  firstNonEmpty(asString(mapVal(loc, "country_cn")), asString(mapVal(loc, "country_code")), asString(m["country"])),
		City:     firstNonEmpty(asString(mapVal(loc, "city_cn")), asString(mapVal(loc, "city"))),
		Org:      firstNonEmpty(asString(m["org"]), asString(mapVal(loc, "owner")), asString(m["owner"])),
	}
	rec.URL = guessURL(rec.Protocol, firstNonEmpty(rec.Host, rec.Domain), rec.IP, rec.Port)
	if raw, err := json.Marshal(m); err == nil {
		if len(raw) > 4096 {
			raw = raw[:4096]
		}
		rec.RawJSON = string(raw)
	}
	return rec
}

func mapAny(m map[string]any, key string) (map[string]any, bool) {
	if m == nil {
		return nil, false
	}
	v, ok := m[key].(map[string]any)
	return v, ok
}

func mapVal(m map[string]any, key string) any {
	if m == nil {
		return nil
	}
	return m[key]
}
