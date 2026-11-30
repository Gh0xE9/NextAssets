package utils

import (
	"net"
	"os"
	"testing"
)

func TestIsIntranetIP(t *testing.T) {
	intranet := []string{
		"10.0.0.1", "192.168.1.20", "172.16.0.5", "172.31.255.255",
		"127.0.0.1", "169.254.1.1", "100.64.0.1",
		"198.18.0.1", "198.18.0.53", "198.19.255.255",
		"::1", "fc00::1",
	}
	public := []string{
		"104.21.53.235", "172.67.219.236", "1.1.1.1", "8.8.8.8",
		"172.32.0.1", "11.0.0.1",
	}
	for _, s := range intranet {
		if !IsIntranetIP(net.ParseIP(s)) {
			t.Errorf("%s should be treated as intranet", s)
		}
	}
	for _, s := range public {
		if IsIntranetIP(net.ParseIP(s)) {
			t.Errorf("%s is a public address, must not be labeled intranet", s)
		}
	}
	if IsIntranetIP(nil) {
		t.Fatal("nil IP is not intranet")
	}
}

func TestGetGeoInfoIntranet(t *testing.T) {
	info, err := GetGeoInfo("198.18.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if info.CountryCode != "LAN" || info.Country != "内网" || info.CountryEn != "Intranet" {
		t.Fatalf("intranet geo = %+v", info)
	}
	info, _ = GetGeoInfo("10.1.2.3")
	if info.CountryCode != "LAN" {
		t.Fatalf("RFC1918 should be intranet, got %+v", info)
	}
}

func TestGetGeoInfoInvalid(t *testing.T) {
	info, err := GetGeoInfo("not-an-ip")
	if err == nil || info.Country != "未知" || info.CountryCode != "" {
		t.Fatalf("invalid IP should be public-unknown, got %+v err=%v", info, err)
	}
}

func TestGetGeoInfoPublicWithDB(t *testing.T) {
	if os.Getenv("GEO_TEST_SKIP_DB") != "" {
		t.Skip("skipped")
	}
	// Resetting sync.Once is not possible; GetGeoInfo uses process-wide DB.
	info, err := GetGeoInfo("104.21.53.235")
	if err != nil {
		t.Fatal(err)
	}
	if info.CountryCode == "LAN" {
		t.Fatalf("Cloudflare anycast must not be intranet: %+v", info)
	}
	// If a country DB is present, expect a real ISO code (typically US).
	found := false
	for _, p := range countryDBPaths() {
		if _, err := os.Stat(p); err == nil {
			found = true
			break
		}
	}
	if !found {
		if info.Country != "未知" {
			t.Fatalf("without a DB, public IPs should be 未知, got %+v", info)
		}
		t.Log("no GeoIP database in this environment; skipped country assertion")
		return
	}
	if info.CountryCode == "" || info.Country == "" || info.Country == "未知" || info.Country == "unknown" {
		t.Fatalf("expected a real country for 104.21.53.235, got %+v", info)
	}
	other, _ := GetGeoInfo("172.67.219.236")
	if other.CountryCode == "" || other.CountryCode == "LAN" {
		t.Fatalf("expected a real country for 172.67.219.236, got %+v", other)
	}
}
