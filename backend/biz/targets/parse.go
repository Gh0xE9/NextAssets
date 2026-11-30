package targets

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

type Kind string

const (
	KindIP     Kind = "ip"
	KindCIDR   Kind = "cidr"
	KindDomain Kind = "domain"
	KindURL    Kind = "url"
)

type Target struct {
	Raw    string `json:"raw"`
	Kind   Kind   `json:"kind"`
	Value  string `json:"value"`
	Hosts  int64  `json:"hosts,omitempty"`
	Error  string `json:"error,omitempty"`
}

type Summary struct {
	URLs       int   `json:"urls"`
	IPs        int   `json:"ips"`
	CIDRs      int   `json:"cidrs"`
	CIDRHosts  int64 `json:"cidr_hosts"`
	Domains    int   `json:"domains"`
	Invalid    int   `json:"invalid"`
	TotalHosts int64 `json:"total_hosts"`
	Pieces     int   `json:"pieces"`
}

// MaxIPv4SplitPrefix is the largest IPv4 block we hand to a scanner as one
// CIDR (a /24). Broader nets are split into this prefix before dispatch.
const MaxIPv4SplitPrefix = 24

// MaxIPv6SplitPrefix is the largest IPv6 block we hand to a scanner as one
// CIDR (a /120, 256 addresses). Broader nets are split first.
const MaxIPv6SplitPrefix = 120

// MaxSplitPieces caps how many CIDR pieces we materialise for one input.
const MaxSplitPieces = 4096

// ParseLines splits mixed user input (newlines, commas, semicolons, spaces)
// into URL, IPv4/IPv6, CIDR and domain targets.
func ParseLines(text string) []Target {
	tokens := strings.FieldsFunc(text, func(r rune) bool {
		return r == '\n' || r == '\r' || r == ',' || r == ';' || r == ' ' || r == '\t'
	})
	seen := map[string]struct{}{}
	out := make([]Target, 0, len(tokens))
	for _, raw := range tokens {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		t := classify(raw)
		key := strings.ToLower(t.Kind.String()+"|"+t.Value) + "|" + t.Error
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, t)
	}
	return out
}

func (k Kind) String() string { return string(k) }

func classify(raw string) Target {
	if strings.HasPrefix(strings.ToLower(raw), "http://") || strings.HasPrefix(strings.ToLower(raw), "https://") {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return Target{Raw: raw, Kind: KindURL, Value: raw, Error: "URL could not be parsed"}
		}
		host := u.Hostname()
		if host == "" {
			return Target{Raw: raw, Kind: KindURL, Value: raw, Error: "URL has no host"}
		}
		// Keep the original URL so the scanner can recover the hostname and SNI.
		return Target{Raw: raw, Kind: KindURL, Value: raw, Hosts: 1}
	}

	if strings.Contains(raw, "/") {
		ip, ipNet, err := net.ParseCIDR(raw)
		if err != nil || ip == nil || ipNet == nil {
			return Target{Raw: raw, Kind: KindCIDR, Value: raw, Error: "invalid CIDR (expected IPv4 or IPv6 prefix)"}
		}
		ones, bits := ipNet.Mask.Size()
		if ones < 0 || bits <= 0 || ones > bits {
			return Target{Raw: raw, Kind: KindCIDR, Value: raw, Error: "invalid CIDR mask"}
		}
		canon := ipNet.String()
		hosts := cidrAddressCount(ones, bits)
		return Target{Raw: raw, Kind: KindCIDR, Value: canon, Hosts: hosts}
	}

	if ip := net.ParseIP(raw); ip != nil {
		return Target{Raw: raw, Kind: KindIP, Value: ip.String(), Hosts: 1}
	}

	host := strings.TrimSuffix(strings.ToLower(raw), ".")
	if isDomain(host) {
		return Target{Raw: raw, Kind: KindDomain, Value: host, Hosts: 1}
	}
	return Target{Raw: raw, Kind: KindIP, Value: raw, Error: "unrecognised target format (need a URL, IP, CIDR or domain)"}
}

func isDomain(s string) bool {
	if s == "" || len(s) > 253 || strings.Contains(s, "://") || strings.ContainsAny(s, " /\\") {
		return false
	}
	labels := strings.Split(s, ".")
	if len(labels) < 2 {
		return false
	}
	for i, lab := range labels {
		if lab == "" || len(lab) > 63 {
			return false
		}
		if lab[0] == '-' || lab[len(lab)-1] == '-' {
			return false
		}
		for _, c := range lab {
			ok := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || (c >= 'A' && c <= 'Z')
			if !ok {
				return false
			}
		}
		if i == len(labels)-1 && (len(lab) < 2 || isAllDigits(lab)) {
			return false
		}
	}
	return true
}

func isAllDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func cidrAddressCount(ones, bits int) int64 {
	hostBits := bits - ones
	if hostBits <= 0 {
		return 1
	}
	if hostBits >= 63 {
		return 1 << 62 // saturate; we never expand this
	}
	n := int64(1) << hostBits
	return n
}

func Summarize(ts []Target) Summary {
	var s Summary
	for _, t := range ts {
		if t.Error != "" {
			s.Invalid++
			continue
		}
		switch t.Kind {
		case KindURL:
			s.URLs++
			s.TotalHosts++
		case KindIP:
			s.IPs++
			s.TotalHosts++
		case KindDomain:
			s.Domains++
			s.TotalHosts++
		case KindCIDR:
			s.CIDRs++
			s.CIDRHosts += t.Hosts
			s.TotalHosts += t.Hosts
		}
	}
	s.Pieces = len(ts) - s.Invalid
	return s
}

// ValidValues returns the normalised values that should be sent to a scan task.
func ValidValues(ts []Target) []string {
	out := make([]string, 0, len(ts))
	for _, t := range ts {
		if t.Error == "" && t.Value != "" {
			out = append(out, t.Value)
		}
	}
	return out
}

// SplitCIDR breaks a CIDR into sub-prefixes no larger than the scanner's
// expand cap (/24 IPv4, /120 IPv6). parts is a hint for how many equal slices
// to aim for when the net is already small enough to stay as one piece.
func SplitCIDR(cidr string, parts int) ([]string, error) {
	_, ipNet, err := net.ParseCIDR(cidr)
	if err != nil {
		return nil, fmt.Errorf("invalid CIDR %s: %w", cidr, err)
	}
	ones, bits := ipNet.Mask.Size()
	targetPrefix := MaxIPv4SplitPrefix
	if bits == 128 {
		targetPrefix = MaxIPv6SplitPrefix
	}
	if parts < 1 {
		parts = 1
	}
	// If the user wants N shards and the net is bigger than one targetPrefix
	// piece, we still split to targetPrefix so every node gets complete blocks.
	if ones >= targetPrefix {
		// Already small; optionally split further only if parts>1 and we have room.
		if parts <= 1 || ones >= bits {
			return []string{ipNet.String()}, nil
		}
		need := ones
		for (1 << (need - ones)) < parts && need < bits {
			need++
		}
		return splitToPrefix(ipNet, ones, bits, need)
	}
	return splitToPrefix(ipNet, ones, bits, targetPrefix)
}

func splitToPrefix(ipNet *net.IPNet, ones, bits, dest int) ([]string, error) {
	if dest < ones {
		dest = ones
	}
	if dest > bits {
		dest = bits
	}
	delta := dest - ones
	n := 1
	if delta > 0 {
		if delta > 12 {
			return nil, fmt.Errorf("CIDR %s is too broad to split automatically (would produce more than %d pieces); use a prefix of /%d or longer", ipNet.String(), MaxSplitPieces, dest-12)
		}
		n = 1 << delta
	}
	if n > MaxSplitPieces {
		return nil, fmt.Errorf("CIDR %s is too broad to split automatically (would produce %d pieces, max %d)", ipNet.String(), n, MaxSplitPieces)
	}
	out := make([]string, 0, n)
	// Walk block by block.
	block := newIP(ipNet.IP).To16()
	if bits == 32 {
		block = newIP(ipNet.IP).To4()
	}
	step := prefixStep(bits, dest)
	mask := net.CIDRMask(dest, bits)
	seen := map[string]struct{}{}
	for i := 0; i < n; i++ {
		ip := append(net.IP(nil), block...)
		sub := &net.IPNet{IP: ip.Mask(mask), Mask: mask}
		s := sub.String()
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			out = append(out, s)
		}
		incIPBy(block, step)
	}
	return out, nil
}

func newIP(ip net.IP) net.IP {
	if v4 := ip.To4(); v4 != nil {
		c := make(net.IP, 4)
		copy(c, v4)
		return c
	}
	c := make(net.IP, 16)
	copy(c, ip.To16())
	return c
}

func prefixStep(bits, destPrefix int) uint64 {
	hostBits := bits - destPrefix
	if hostBits >= 64 {
		// Should be rejected earlier.
		return 1
	}
	return 1 << hostBits
}

func incIPBy(ip net.IP, step uint64) {
	if step == 0 {
		return
	}
	// Add step to the integer representation of ip.
	carry := step
	for i := len(ip) - 1; i >= 0 && carry > 0; i-- {
		sum := uint64(ip[i]) + (carry & 0xff)
		ip[i] = byte(sum)
		carry = (carry >> 8) + (sum >> 8)
	}
}

// NormalizeForScan parses mixed input and replaces each CIDR with the
// sub-prefixes the scanner can expand safely. Invalid entries are returned
// as errors rather than silently dropped.
func NormalizeForScan(inputs []string) (values []string, invalid []Target, err error) {
	text := strings.Join(inputs, "\n")
	parsed := ParseLines(text)
	for _, t := range parsed {
		if t.Error != "" {
			invalid = append(invalid, t)
			continue
		}
		if t.Kind == KindCIDR {
			parts, e := SplitCIDR(t.Value, 1)
			if e != nil {
				return nil, invalid, e
			}
			values = append(values, parts...)
			continue
		}
		values = append(values, t.Value)
	}
	if len(values) == 0 && len(invalid) > 0 {
		return nil, invalid, fmt.Errorf("%s", invalid[0].Error)
	}
	return values, invalid, nil
}

// Shard distributes normalised targets across n online nodes. CIDRs are split
// first, then packed by estimated host count so slices stay roughly even.
func Shard(inputs []string, n int) ([][]string, error) {
	if n < 1 {
		n = 1
	}
	values, invalid, err := NormalizeForScan(inputs)
	if err != nil {
		return nil, err
	}
	if len(invalid) > 0 && len(values) == 0 {
		return nil, fmt.Errorf("%s", invalid[0].Error)
	}
	if n == 1 || len(values) <= 1 {
		return [][]string{values}, nil
	}
	type piece struct {
		v     string
		hosts int64
	}
	pieces := make([]piece, 0, len(values))
	for _, v := range values {
		h := int64(1)
		if strings.Contains(v, "/") {
			if _, ipNet, e := net.ParseCIDR(v); e == nil {
				ones, bits := ipNet.Mask.Size()
				h = cidrAddressCount(ones, bits)
			}
		}
		pieces = append(pieces, piece{v: v, hosts: h})
	}
	shards := make([][]string, n)
	loads := make([]int64, n)
	for _, p := range pieces {
		idx := 0
		for i := 1; i < n; i++ {
			if loads[i] < loads[idx] {
				idx = i
			}
		}
		shards[idx] = append(shards[idx], p.v)
		loads[idx] += p.hosts
	}
	// Drop empty shards; caller maps remaining shards onto nodes.
	out := shards[:0]
	for _, s := range shards {
		if len(s) > 0 {
			out = append(out, s)
		}
	}
	return out, nil
}
