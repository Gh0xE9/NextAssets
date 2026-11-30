package passive

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// HTTPDoer is the subset of http.Client used by vendor clients so tests can stub it.
type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

type VendorError struct {
	Platform string
	Status   int
	Message  string
}

func (e *VendorError) Error() string {
	p := e.Platform
	if p == "" {
		p = "vendor"
	}
	if e.Status > 0 {
		return fmt.Sprintf("%s: %s (HTTP %d)", p, e.Message, e.Status)
	}
	return fmt.Sprintf("%s: %s", p, e.Message)
}

func redact(s string) string {
	// Never leak tokens that might have been echoed by a vendor or stuck in a URL.
	low := strings.ToLower(s)
	for _, key := range []string{"api-key=", "key=", "token=", "x-quaketoken", "authorization:"} {
		if i := strings.Index(low, key); i >= 0 {
			return strings.TrimSpace(s[:i]) + key + "[redacted]"
		}
	}
	return s
}

func doJSON(ctx context.Context, doer HTTPDoer, method, rawURL string, headers map[string]string, body any) (int, []byte, error) {
	if doer == nil {
		doer = &http.Client{Timeout: 30 * time.Second}
	}
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, rdr)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "NextAssets-passive-mapping")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := doer.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("%s", redact(err.Error()))
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, data, nil
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Credentials holds the official auth material stored in system settings.
// Values must never be logged or returned to the client in full.
type Credentials struct {
	FOFAEmail  string
	FOFAKey    string
	HunterKey  string
	QuakeKey   string
}

func (c Credentials) Has(platform string) bool {
	switch platform {
	case PlatformFOFA:
		return strings.TrimSpace(c.FOFAKey) != ""
	case PlatformHunter:
		return strings.TrimSpace(c.HunterKey) != ""
	case PlatformQuake:
		return strings.TrimSpace(c.QuakeKey) != ""
	default:
		return false
	}
}

// CountResult is a per-platform total plus a tiny sample. The full set is not fetched.
type CountResult struct {
	Platform string   `json:"platform"`
	Query    string   `json:"query"`
	Total    int64    `json:"total"`
	Sample   []Record `json:"sample"`
	Error    string   `json:"error,omitempty"`
	Quota    string   `json:"quota,omitempty"`
}

type PullPage struct {
	Records []Record
	Total   int64
	Next    string
	HasMore bool
}
