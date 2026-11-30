package scanner

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

const maxWebRedirects = 5

type redirectHop struct {
	Status int    `json:"status"`
	From   string `json:"from"`
	To     string `json:"to"`
}

func isRedirectStatus(code int) bool {
	return code == 301 || code == 302 || code == 303 || code == 307 || code == 308
}

func normalizeHost(host string) string {
	host = strings.TrimSpace(strings.ToLower(host))
	host = strings.TrimSuffix(host, ".")
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return host
}

// isWWWApexSibling reports whether a and b are example.com and www.example.com.
func isWWWApexSibling(a, b string) bool {
	a, b = normalizeHost(a), normalizeHost(b)
	if a == "" || b == "" || a == b {
		return false
	}
	return a == "www."+b || b == "www."+a
}

// canFollowRedirect allows same-host hops (including http→https) and www/apex
// promotions of the scanned host. Arbitrary off-site Locations are not followed.
func canFollowRedirect(fromHost, toHost, originHost string) bool {
	from, to, origin := normalizeHost(fromHost), normalizeHost(toHost), normalizeHost(originHost)
	if to == "" {
		return false
	}
	if to == from || to == origin {
		return true
	}
	if isWWWApexSibling(to, from) || isWWWApexSibling(to, origin) {
		return true
	}
	return false
}

func resolveRedirect(current *url.URL, location string) (*url.URL, error) {
	location = strings.TrimSpace(location)
	if location == "" || current == nil {
		return nil, fmt.Errorf("empty redirect location")
	}
	return current.Parse(location)
}

func hostsOfURL(u *url.URL) string {
	if u == nil {
		return ""
	}
	return normalizeHost(u.Host)
}

// stayOnDialIP reports whether the next hop should reuse the original dial IP
// (same host or a www/apex sibling) rather than resolving the new hostname.
func stayOnDialIP(fromHost, toHost, originHost string) bool {
	to := normalizeHost(toHost)
	return to == normalizeHost(fromHost) || to == normalizeHost(originHost) ||
		isWWWApexSibling(to, fromHost) || isWWWApexSibling(to, originHost)
}

func uniqueOtherHosts(origin string, hops []redirectHop, final *url.URL) []string {
	seen := map[string]bool{normalizeHost(origin): true}
	var out []string
	add := func(h string) {
		h = normalizeHost(h)
		if h == "" || seen[h] || net.ParseIP(h) != nil {
			return
		}
		if !(h == normalizeHost(origin) || isWWWApexSibling(h, origin)) {
			return
		}
		seen[h] = true
		out = append(out, h)
	}
	for _, hop := range hops {
		if u, err := url.Parse(hop.To); err == nil {
			add(u.Host)
		} else {
			add(hop.To)
		}
	}
	if final != nil {
		add(final.Host)
	}
	return out
}

// applyStayPort keeps the current hop's port when a Location omits one and we
// stay on the original dial IP (typical www/apex promotion).
func applyStayPort(next, current *url.URL) {
	if next == nil || current == nil {
		return
	}
	if _, _, err := net.SplitHostPort(next.Host); err == nil {
		return
	}
	_, port, err := net.SplitHostPort(current.Host)
	if err != nil || port == "" {
		return
	}
	host := normalizeHost(next.Host)
	if host == "" {
		host = next.Host
	}
	next.Host = net.JoinHostPort(host, port)
}
