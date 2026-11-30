package passive

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// Record is a vendor-neutral asset row produced by a mapping platform.
type Record struct {
	Platform string
	IP       string
	Port     int
	Host     string
	Domain   string
	URL      string
	Title    string
	Protocol string
	Country  string
	City     string
	Server   string
	Org      string
	RawJSON  string
}

func (r Record) DedupKey() string {
	if u := strings.TrimSpace(r.URL); u != "" {
		return "url:" + strings.ToLower(u)
	}
	host := strings.ToLower(strings.TrimSpace(r.Host))
	if host == "" {
		host = strings.ToLower(strings.TrimSpace(r.Domain))
	}
	if host == "" {
		host = strings.TrimSpace(r.IP)
	}
	if host == "" {
		return ""
	}
	if r.Port > 0 {
		return fmt.Sprintf("hp:%s:%d", host, r.Port)
	}
	return "h:" + host
}

func (r Record) ScanTarget() string {
	if u := strings.TrimSpace(r.URL); u != "" {
		if parsed, err := url.Parse(u); err == nil && parsed.Host != "" {
			// Drop path/query so a scan task treats this as one host.
			if parsed.Scheme == "" {
				parsed.Scheme = "http"
			}
			return parsed.Scheme + "://" + parsed.Host
		}
		return u
	}
	if d := strings.TrimSpace(r.Domain); d != "" {
		return d
	}
	if h := strings.TrimSpace(r.Host); h != "" && net.ParseIP(h) == nil && !strings.Contains(h, "://") {
		return h
	}
	if ip := strings.TrimSpace(r.IP); ip != "" {
		return ip
	}
	return strings.TrimSpace(r.Host)
}

func asInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int32:
		return int(n)
	case int64:
		return int(n)
	case float64:
		return int(n)
	case string:
		s := strings.TrimSpace(n)
		if s == "" {
			return 0
		}
		i, _ := strconv.Atoi(s)
		return i
	default:
		return 0
	}
}

func asString(v any) string {
	switch s := v.(type) {
	case string:
		return strings.TrimSpace(s)
	case float64:
		if s == float64(int64(s)) {
			return strconv.FormatInt(int64(s), 10)
		}
		return strconv.FormatFloat(s, 'f', -1, 64)
	case int:
		return strconv.Itoa(s)
	default:
		return ""
	}
}

func guessURL(protocol, host, ip string, port int) string {
	h := strings.TrimSpace(host)
	if h == "" {
		h = strings.TrimSpace(ip)
	}
	if h == "" {
		return ""
	}
	if strings.HasPrefix(h, "http://") || strings.HasPrefix(h, "https://") {
		return h
	}
	scheme := "http"
	p := strings.ToLower(protocol)
	if p == "https" || port == 443 || port == 8443 {
		scheme = "https"
	}
	if port > 0 && port != 80 && port != 443 {
		if strings.Contains(h, ":") && net.ParseIP(h) != nil && net.ParseIP(h).To4() == nil {
			return fmt.Sprintf("%s://[%s]:%d", scheme, h, port)
		}
		return fmt.Sprintf("%s://%s:%d", scheme, h, port)
	}
	return scheme + "://" + h
}

func platformList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		p = strings.ToLower(strings.TrimSpace(p))
		if p == "夸克" {
			p = PlatformQuake
		}
		if p == "鹰图" {
			p = PlatformHunter
		}
		if p == PlatformFOFA || p == PlatformHunter || p == PlatformQuake {
			out = append(out, p)
		}
	}
	return out
}

func uniquePlatforms(in []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, p := range in {
		p = strings.ToLower(strings.TrimSpace(p))
		if p == "夸克" {
			p = PlatformQuake
		}
		if p == "鹰图" {
			p = PlatformHunter
		}
		if p != PlatformFOFA && p != PlatformHunter && p != PlatformQuake {
			continue
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	return out
}
