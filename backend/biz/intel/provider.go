package intel

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// HTTPDoer is the subset of http.Client used by vendor clients so tests can stub it.
type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

// ProviderError is a vendor-side failure. The message never contains credentials.
type ProviderError struct {
	Provider string
	Status   int
	Code     string
	Message  string
}

func (e *ProviderError) Error() string {
	p := e.Provider
	if p == "" {
		p = "provider"
	}
	if e.Code != "" {
		return fmt.Sprintf("%s: %s (code %s)", p, e.Message, e.Code)
	}
	if e.Status > 0 {
		return fmt.Sprintf("%s: %s (HTTP %d)", p, e.Message, e.Status)
	}
	return fmt.Sprintf("%s: %s", p, e.Message)
}

// ErrNotConfigured is returned when the selected provider has no credentials.
var ErrNotConfigured = fmt.Errorf("provider credentials are not configured")

// ErrUnsupported is returned for a lookup the selected provider does not offer.
var ErrUnsupported = fmt.Errorf("the selected provider does not offer this lookup")

// Provider is the vendor-neutral contract behind the console. Every call
// returns records in the normalized form; raw vendor JSON never leaves this package.
type Provider interface {
	Name() string
	// ICPByCompany lists the websites filed by a company (name or credit code).
	ICPByCompany(ctx context.Context, company string) ([]ICPRecord, string, error)
	// ICPByDomain looks up the filing of one domain; may return ErrUnsupported.
	ICPByDomain(ctx context.Context, domain string) ([]ICPRecord, string, error)
	// Equity returns the penetration tree for a company.
	Equity(ctx context.Context, company string, level int) (*EquityResult, error)
}

var (
	reDomain  = regexp.MustCompile(`^(?i)(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,}$`)
	reIPv4    = regexp.MustCompile(`^\d{1,3}(?:\.\d{1,3}){3}$`)
	rePercent = regexp.MustCompile(`^\d+(?:\.\d+)?$`)
)

// NormalizeDomain accepts a bare domain or a URL and returns the registrable
// host (lower case, no port, no wildcard prefix), or "" when it is not a domain.
func NormalizeDomain(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return ""
	}
	if strings.Contains(s, "://") {
		if u, err := url.Parse(s); err == nil && u.Hostname() != "" {
			s = u.Hostname()
		} else {
			return ""
		}
	} else if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	if h, _, err := net.SplitHostPort(s); err == nil {
		s = h
	}
	s = strings.TrimPrefix(s, "*.")
	s = strings.TrimSuffix(s, ".")
	if reIPv4.MatchString(s) || net.ParseIP(s) != nil {
		return ""
	}
	if !reDomain.MatchString(s) {
		return ""
	}
	return s
}

// NormalizeCompany strips URL/host noise from a company keyword.
func NormalizeCompany(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "*.")
	return strings.TrimSpace(strings.TrimSuffix(s, "."))
}

func formatPercent(s string) string {
	s = strings.TrimSpace(s)
	if rePercent.MatchString(s) {
		return s + "%"
	}
	return s
}

func str(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case json.Number:
		return t.String()
	case bool:
		if t {
			return "true"
		}
		return "false"
	}
	return ""
}

// pick returns the first non-empty value among aliases of a vendor field.
func pick(m map[string]any, aliases ...string) string {
	for _, a := range aliases {
		if v := str(m[a]); v != "" {
			return v
		}
	}
	return ""
}

// fetchJSON performs one GET and returns the status and a size-capped body.
func fetchJSON(ctx context.Context, doer HTTPDoer, rawURL string, headers map[string]string) (int, []byte, error) {
	if doer == nil {
		doer = &http.Client{Timeout: 30 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, bytes.NewReader(nil))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "NextAssets-enterprise-intel")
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

// redact removes tokens that a vendor may echo in an error or a URL.
func redact(s string) string {
	low := strings.ToLower(s)
	for _, key := range []string{"token=", "key=", "secret", "authorization:"} {
		if i := strings.Index(low, key); i >= 0 {
			return strings.TrimSpace(s[:i]) + key + "[redacted]"
		}
	}
	return s
}
