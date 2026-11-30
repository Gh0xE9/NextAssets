package vulnlink

import (
	"strings"
	"testing"
)

func TestExtractTargets(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want []string // ip|host|port or url
	}{
		{
			name: "fscan credential",
			in:   []string{"redis weak credentials", "Weak credentials found on 172.21.0.7:6379: username default, password ****"},
			want: []string{"172.21.0.7|172.21.0.7|6379"},
		},
		{
			name: "fscan vuln line",
			in:   []string{"CVE-2021-41773", "Target 10.0.0.8:8080 (http) matched vulnerability: path traversal"},
			want: []string{"10.0.0.8|10.0.0.8|8080"},
		},
		{
			name: "url with path",
			in:   []string{"https://app.gh0xe9.top:8443/login"},
			want: []string{"|app.gh0xe9.top|8443|https://app.gh0xe9.top:8443/login"},
		},
		{
			name: "https default port",
			in:   []string{"see https://shop.example.com/admin"},
			want: []string{"|shop.example.com|443|https://shop.example.com/admin"},
		},
		{
			name: "bare ip and domain in short field",
			in:   []string{"192.168.1.10", "db.internal.corp"},
			want: []string{"192.168.1.10|192.168.1.10|0", "|db.internal.corp|0"},
		},
		{
			name: "ignores file-like names",
			in:   []string{"config.json listed in report.xml"},
			want: nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ExtractTargets(tc.in...)
			if tc.want == nil {
				if len(got) != 0 {
					t.Fatalf("want no targets, got %+v", got)
				}
				return
			}
			for _, w := range tc.want {
				if !hasTarget(got, w) {
					t.Fatalf("missing %s in %+v", w, got)
				}
			}
		})
	}
}

func hasTarget(ts []Target, spec string) bool {
	parts := strings.Split(spec, "|")
	for len(parts) < 4 {
		parts = append(parts, "")
	}
	for _, t := range ts {
		port := "0"
		if t.Port != 0 {
			port = itoa(t.Port)
		}
		if t.IP == parts[0] && t.Host == parts[1] && port == parts[2] && (parts[3] == "" || t.URL == parts[3]) {
			return true
		}
	}
	return false
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}
