package watch

import (
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"strconv"
	"strings"
	"time"
)

// CertInfo is the certificate fields we surface and alert on.
type CertInfo struct {
	Subject    string    `json:"subject"`
	Issuer     string    `json:"issuer"`
	NotBefore  time.Time `json:"not_before"`
	NotAfter   time.Time `json:"not_after"`
	DNSNames   []string  `json:"dns_names"`
	DaysLeft   int       `json:"days_left"`
	Present    bool      `json:"present"`
}

// AssetView is the inventory fields needed to evaluate watch rules.
type AssetView struct {
	ID      int64
	IP      string
	Domain  string
	Port    int
	Service string
	Title   string
	Cert    CertInfo
}

type rawCtx struct {
	Port    any    `json:"port"`
	Service string `json:"service"`
	Title   string `json:"title"`
	Cert    any    `json:"cert"`
}

// ParseAssetContext reads port, service and certificate metadata from an
// asset's JSON context. The cert field may be a JSON object, a JSON string,
// or a PEM block.
func ParseAssetContext(ctx string, now time.Time) AssetView {
	var out AssetView
	if strings.TrimSpace(ctx) == "" {
		return out
	}
	var raw rawCtx
	if err := json.Unmarshal([]byte(ctx), &raw); err != nil {
		return out
	}
	out.Port = coercePort(raw.Port)
	out.Service = raw.Service
	out.Title = raw.Title
	out.Cert = ParseCert(raw.Cert, now)
	return out
}

func coercePort(v any) int {
	switch p := v.(type) {
	case float64:
		return int(p)
	case json.Number:
		n, _ := p.Int64()
		return int(n)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(p))
		return n
	}
	return 0
}

// ParseCert accepts the various encodings used in asset context.
func ParseCert(v any, now time.Time) CertInfo {
	if v == nil {
		return CertInfo{}
	}
	switch c := v.(type) {
	case map[string]any:
		return certFromMap(c, now)
	case string:
		s := strings.TrimSpace(c)
		if s == "" {
			return CertInfo{}
		}
		if strings.Contains(s, "BEGIN CERTIFICATE") {
			return certFromPEM(s, now)
		}
		var m map[string]any
		if json.Unmarshal([]byte(s), &m) == nil {
			return certFromMap(m, now)
		}
	}
	return CertInfo{}
}

func certFromMap(m map[string]any, now time.Time) CertInfo {
	info := CertInfo{Present: true}
	info.Subject, _ = m["subject"].(string)
	info.Issuer, _ = m["issuer"].(string)
	info.NotBefore = parseTime(m["not_before"])
	info.NotAfter = parseTime(m["not_after"])
	switch dns := m["dns_names"].(type) {
	case []any:
		for _, x := range dns {
			if s, ok := x.(string); ok && s != "" {
				info.DNSNames = append(info.DNSNames, s)
			}
		}
	case []string:
		info.DNSNames = dns
	case string:
		if dns != "" {
			info.DNSNames = []string{dns}
		}
	}
	if !info.NotAfter.IsZero() {
		info.DaysLeft = daysLeft(info.NotAfter, now)
	}
	return info
}

func certFromPEM(s string, now time.Time) CertInfo {
	block, _ := pem.Decode([]byte(s))
	if block == nil {
		return CertInfo{}
	}
	c, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return CertInfo{}
	}
	info := CertInfo{
		Present:   true,
		Subject:   c.Subject.String(),
		Issuer:    c.Issuer.String(),
		NotBefore: c.NotBefore.UTC(),
		NotAfter:  c.NotAfter.UTC(),
		DNSNames:  c.DNSNames,
	}
	info.DaysLeft = daysLeft(info.NotAfter, now)
	return info
}

func parseTime(v any) time.Time {
	s, _ := v.(string)
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	for _, layout := range []string{
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05 MST",
		"2006-01-02",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

func daysLeft(expiry, now time.Time) int {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	d := expiry.UTC().Sub(now.UTC())
	// Floor toward -inf so an expired cert is negative.
	return int(d.Hours() / 24)
}

// ParsePortList reads a comma/space/newline separated port list.
func ParsePortList(s string) []int {
	var out []int
	seen := map[int]bool{}
	for _, part := range strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\n' || r == ';' || r == '/'
	}) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, "-") {
			a, b, ok := strings.Cut(part, "-")
			lo, err1 := strconv.Atoi(strings.TrimSpace(a))
			hi, err2 := strconv.Atoi(strings.TrimSpace(b))
			if !ok || err1 != nil || err2 != nil || lo < 1 || hi > 65535 || lo > hi || hi-lo > 100 {
				continue
			}
			for p := lo; p <= hi; p++ {
				if !seen[p] {
					seen[p] = true
					out = append(out, p)
				}
			}
			continue
		}
		p, err := strconv.Atoi(part)
		if err != nil || p < 1 || p > 65535 || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// ParseWindows reads expiry windows in days (e.g. "30,14,7").
func ParseWindows(s string) []int {
	var out []int
	seen := map[int]bool{}
	for _, part := range strings.Split(s, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || n < 0 || n > 3650 || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out
}

// WindowFor returns the tightest configured window the days-left value
// falls into, or -1 if it is outside every window (and not expired).
// An expired cert is always window 0.
func WindowFor(daysLeft int, windows []int) int {
	if daysLeft < 0 {
		return 0
	}
	best := -1
	for _, w := range windows {
		if daysLeft <= w && (best < 0 || w < best) {
			best = w
		}
	}
	return best
}

// DefaultCriticalPorts is the shipped watch list (management, data stores,
// and other ports that are rarely intended to be exposed publicly).
const DefaultCriticalPorts = "21,22,23,25,110,143,445,1433,1521,2049,2375,2376,3306,3389,5432,5900,6379,9200,11211,27017"

// DefaultWindows is the shipped expiry reminder schedule.
const DefaultWindows = "30,14,7"
