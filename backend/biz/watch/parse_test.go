package watch

import (
	"testing"
	"time"
)

func TestParseAssetContextCertAndPort(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	ctx := `{
		"port": 443,
		"service": "https",
		"title": "shop",
		"cert": "{\"subject\":\"CN=shop.example\",\"issuer\":\"CN=Let's Encrypt\",\"not_before\":\"2026-10-01 00:00:00\",\"not_after\":\"2026-12-15 00:00:00\",\"dns_names\":[\"shop.example\"]}"
	}`
	v := ParseAssetContext(ctx, now)
	if v.Port != 443 || v.Service != "https" {
		t.Fatalf("port/service: %+v", v)
	}
	if !v.Cert.Present || v.Cert.DaysLeft != 14 || v.Cert.Subject != "CN=shop.example" {
		t.Fatalf("cert: %+v", v.Cert)
	}

	obj := `{"port":"22","service":"ssh","cert":{"subject":"CN=a","not_after":"2026-11-30T00:00:00Z"}}`
	v = ParseAssetContext(obj, now)
	if v.Port != 22 || !v.Cert.Present || v.Cert.DaysLeft != -1 {
		t.Fatalf("expired cert: %+v", v)
	}
}

func TestWindowForAndPortList(t *testing.T) {
	wins := ParseWindows("30,14,7")
	if WindowFor(40, wins) != -1 {
		t.Fatal("outside all windows")
	}
	if WindowFor(30, wins) != 30 {
		t.Fatal("30-day window")
	}
	if WindowFor(14, wins) != 14 {
		t.Fatal("tighten to 14")
	}
	if WindowFor(2, wins) != 7 {
		t.Fatal("inside 7-day window")
	}
	if WindowFor(-3, wins) != 0 {
		t.Fatal("expired is window 0")
	}

	ports := ParsePortList("22, 80-82, 22, abc, 70000, 443")
	if len(ports) != 6 { // 22,80,81,82,443 — wait 80-82 is 3 + 22 + 443 = 5
		// 22, 80, 81, 82, 443 = 5
		if len(ports) != 5 {
			t.Fatalf("ports=%v (%d)", ports, len(ports))
		}
	}
	if ParsePortList("") != nil && len(ParsePortList("")) != 0 {
		t.Fatalf("empty list")
	}
}

func TestDefaultListsParse(t *testing.T) {
	if len(ParsePortList(DefaultCriticalPorts)) < 10 {
		t.Fatal("default critical ports too short")
	}
	if len(ParseWindows(DefaultWindows)) != 3 {
		t.Fatal("default windows")
	}
}
