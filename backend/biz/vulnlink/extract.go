package vulnlink

import (
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Target is a host / address extracted from a vulnerability record.
type Target struct {
	Host string
	IP   string
	Port int
	URL  string
	Raw  string
}

var (
	reURL      = regexp.MustCompile(`(?i)\bhttps?://[^\s,;)"']+`)
	reHostPort = regexp.MustCompile(`(?i)\b(?:(?:[a-z0-9-]+\.)+[a-z]{2,}|(?:\d{1,3}\.){3}\d{1,3}|\[[0-9a-f:]+\])(?::(\d{2,5}))\b`)
	reIPv4     = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	reDomain   = regexp.MustCompile(`(?i)\b(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,}\b`)
)

// ExtractTargets pulls IPs, host:port pairs and URLs from vulnerability text.
// It is intentionally conservative: it ignores obviously invalid ports and
// common words that look like domains in prose.
func ExtractTargets(parts ...string) []Target {
	var out []Target
	seen := map[string]bool{}
	add := func(t Target) {
		t.Host = strings.ToLower(strings.TrimSpace(t.Host))
		t.IP = strings.TrimSpace(t.IP)
		t.URL = strings.TrimSpace(t.URL)
		t.Raw = strings.TrimSpace(t.Raw)
		if t.Host == "" && t.IP == "" && t.URL == "" {
			return
		}
		if ip := net.ParseIP(t.Host); ip != nil {
			t.IP = ip.String()
			if ip.To4() != nil {
				t.Host = t.IP
			}
		}
		// A port-less IP/host is redundant once a host:port for the same
		// address is already known; keeping it would match every port on that host.
		if t.Port == 0 && t.URL == "" {
			for _, e := range out {
				if e.Port > 0 && ((t.IP != "" && e.IP == t.IP) || (t.Host != "" && e.Host == t.Host)) {
					return
				}
			}
		}
		key := t.IP + "|" + t.Host + "|" + strconv.Itoa(t.Port) + "|" + t.URL
		if seen[key] {
			return
		}
		// If we now have a ported target, drop earlier port-less ones for the same host.
		if t.Port > 0 {
			filtered := out[:0]
			for _, e := range out {
				if e.Port == 0 && e.URL == "" && ((t.IP != "" && e.IP == t.IP) || (t.Host != "" && e.Host == t.Host)) {
					delete(seen, e.IP+"|"+e.Host+"|0|")
					continue
				}
				filtered = append(filtered, e)
			}
			out = filtered
		}
		seen[key] = true
		out = append(out, t)
	}

	text := strings.Join(parts, "\n")
	if text == "" {
		return nil
	}

	for _, raw := range reURL.FindAllString(text, -1) {
		raw = strings.TrimRight(raw, ".,;)]")
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			continue
		}
		host := u.Hostname()
		port := 0
		if p := u.Port(); p != "" {
			port, _ = strconv.Atoi(p)
		} else if strings.EqualFold(u.Scheme, "https") {
			port = 443
		} else if strings.EqualFold(u.Scheme, "http") {
			port = 80
		}
		t := Target{Host: host, Port: port, URL: raw, Raw: raw}
		if ip := net.ParseIP(host); ip != nil {
			t.IP = ip.String()
		}
		add(t)
	}

	for _, m := range reHostPort.FindAllStringSubmatch(text, -1) {
		raw := m[0]
		port, _ := strconv.Atoi(m[1])
		if port < 1 || port > 65535 {
			continue
		}
		host, _, err := net.SplitHostPort(normalizeHostPort(raw))
		if err != nil {
			// already host:port without brackets for IPv4
			if i := strings.LastIndex(raw, ":"); i > 0 {
				host = raw[:i]
			} else {
				continue
			}
		}
		t := Target{Host: host, Port: port, Raw: raw}
		if ip := net.ParseIP(host); ip != nil {
			t.IP = ip.String()
		}
		add(t)
	}

	for _, raw := range reIPv4.FindAllString(text, -1) {
		if ip := net.ParseIP(raw); ip != nil && ip.To4() != nil {
			add(Target{Host: ip.String(), IP: ip.String(), Raw: raw})
		}
	}

	// Bare domains, but only from short structured fields (avoid matching
	// every word in a long description). The first 400 runes of each part
	// are scanned; skip reserved / documentation suffixes.
	for _, part := range parts {
		if part == "" {
			continue
		}
		snip := part
		if len(snip) > 400 {
			snip = snip[:400]
		}
		for _, raw := range reDomain.FindAllString(snip, -1) {
			low := strings.ToLower(raw)
			if skipDomain(low) {
				continue
			}
			add(Target{Host: low, Raw: raw})
		}
	}
	return out
}

func normalizeHostPort(s string) string {
	if strings.HasPrefix(s, "[") {
		return s
	}
	return s
}

func skipDomain(d string) bool {
	switch {
	case strings.HasSuffix(d, ".example"), strings.HasSuffix(d, ".invalid"), strings.HasSuffix(d, ".localhost"):
		return true
	case d == "localhost" || strings.HasSuffix(d, ".local"):
		return true
	}
	// File-like suffixes that show up in vulnerability names.
	for _, suf := range []string{".json", ".txt", ".xml", ".yml", ".yaml", ".log", ".conf", ".php", ".js", ".css", ".html"} {
		if strings.HasSuffix(d, suf) {
			return true
		}
	}
	return false
}
