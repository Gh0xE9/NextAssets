package utils

import (
	"fmt"
	"net"
	"os"
	"strings"
	"sync"

	"github.com/oschwald/geoip2-golang"
)

func geoCityPath() string {
	if v := os.Getenv("GEOLITE_CITY_PATH"); v != "" {
		return v
	}
	return "./GeoLite2-City.mmdb"
}

func geoASNPath() string {
	if v := os.Getenv("GEOLITE_ASN_PATH"); v != "" {
		return v
	}
	return "./GeoLite2-ASN.mmdb"
}

func countryDBPaths() []string {
	var paths []string
	for _, key := range []string{"GEOLITE_CITY_PATH", "GEOIP_COUNTRY_PATH", "GEOLITE_COUNTRY_PATH"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			paths = append(paths, v)
		}
	}
	paths = append(paths,
		geoCityPath(),
		"/app/mmdb/GeoLite2-City.mmdb",
		"/app/mmdb/dbip-country-lite.mmdb",
		"/app/mmdb-builtin/dbip-country-lite.mmdb",
		"./mmdb/GeoLite2-City.mmdb",
		"./mmdb/dbip-country-lite.mmdb",
		"./scanner/mmdb/dbip-country-lite.mmdb",
		"../mmdb/dbip-country-lite.mmdb",
		"./GeoLite2-City.mmdb",
		"./dbip-country-lite.mmdb",
	)
	seen := map[string]bool{}
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

var (
	geoDB     *geoip2.Reader
	geoDBOnce sync.Once
	asnDB     *geoip2.Reader
	asnDBOnce sync.Once
)

func getGeoDB() (*geoip2.Reader, error) {
	var err error
	geoDBOnce.Do(func() {
		for _, path := range countryDBPaths() {
			if _, statErr := os.Stat(path); statErr != nil {
				continue
			}
			var db *geoip2.Reader
			db, err = geoip2.Open(path)
			if err != nil {
				fmt.Printf("Warning: cannot open the GeoIP database %s: %v\n", path, err)
				continue
			}
			geoDB = db
			err = nil
			return
		}
		if err == nil {
			err = os.ErrNotExist
		}
		fmt.Printf("Warning: no GeoIP country database found (GeoLite2 or DB-IP lite)\n")
		geoDB = nil
	})
	return geoDB, err
}

func getASNDB() (*geoip2.Reader, error) {
	var err error
	asnDBOnce.Do(func() {
		asnDB, err = geoip2.Open(geoASNPath())
		if err != nil {
			fmt.Printf("Warning: cannot open the GeoIP ASN database: %v\n", err)
			asnDB = nil
		}
	})
	return asnDB, err
}

type GeoInfo struct {
	Country     string
	CountryIcon string
	Province    string
	CountryEn   string
	CountryCode string
}

// IntranetGeo is returned for RFC1918, loopback, link-local, CGNAT, and
// RFC 2544 benchmark ranges (198.18.0.0/15), including fake-IP DNS sinks.
func IntranetGeo() *GeoInfo {
	return &GeoInfo{
		Country:     "内网",
		CountryIcon: "lan",
		Province:    "",
		CountryEn:   "Intranet",
		CountryCode: "LAN",
	}
}

// UnknownPublicGeo is returned for a public address with no GeoIP match.
// It must not be labeled as an intranet address in the UI.
func UnknownPublicGeo() *GeoInfo {
	return &GeoInfo{
		Country:     "未知",
		CountryIcon: "",
		Province:    "",
		CountryEn:   "Unknown",
		CountryCode: "",
	}
}

// IsIntranetIP reports whether ip is a non-public address that should be
// shown as 内网 rather than looked up in GeoIP.
func IsIntranetIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		// RFC 2544 benchmarking / some "fake IP" DNS resolvers
		if ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19) {
			return true
		}
		// RFC 6598 shared address space (CGNAT), in case the stdlib build
		// does not treat it as IsPrivate.
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return true
		}
	}
	return false
}

func GetGeoInfo(ipStr string) (*GeoInfo, error) {
	ip := net.ParseIP(strings.TrimSpace(ipStr))
	if ip == nil {
		return UnknownPublicGeo(), fmt.Errorf("invalid IP")
	}
	if IsIntranetIP(ip) {
		return IntranetGeo(), nil
	}
	db, err := getGeoDB()
	if err != nil || db == nil {
		return UnknownPublicGeo(), nil
	}
	if info := geoFromCity(db, ip); info != nil {
		return info, nil
	}
	if info := geoFromCountry(db, ip); info != nil {
		return info, nil
	}
	return UnknownPublicGeo(), nil
}

func geoFromCity(db *geoip2.Reader, ip net.IP) *GeoInfo {
	record, err := db.City(ip)
	if err != nil || record == nil || record.Country.IsoCode == "" {
		return nil
	}
	province := ""
	if len(record.Subdivisions) > 0 {
		province = firstName(record.Subdivisions[0].Names, "zh-CN", "en")
	}
	return &GeoInfo{
		Country:     firstName(record.Country.Names, "zh-CN", "en"),
		CountryIcon: strings.ToLower(record.Country.IsoCode),
		Province:    province,
		CountryEn:   firstName(record.Country.Names, "en"),
		CountryCode: strings.ToLower(record.Country.IsoCode),
	}
}

func geoFromCountry(db *geoip2.Reader, ip net.IP) *GeoInfo {
	record, err := db.Country(ip)
	if err != nil || record == nil || record.Country.IsoCode == "" {
		return nil
	}
	return &GeoInfo{
		Country:     firstName(record.Country.Names, "zh-CN", "en"),
		CountryIcon: strings.ToLower(record.Country.IsoCode),
		CountryEn:   firstName(record.Country.Names, "en"),
		CountryCode: strings.ToLower(record.Country.IsoCode),
	}
}

func firstName(names map[string]string, keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(names[k]); v != "" {
			return v
		}
	}
	for _, v := range names {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func GetASN(ipStr string) (string, error) {
	db, err := getASNDB()
	if err != nil || db == nil {
		return "", nil
	}
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return "", fmt.Errorf("invalid IP")
	}
	record, err := db.ASN(ip)
	if err != nil {
		return "", nil
	}
	if record.AutonomousSystemNumber == 0 && record.AutonomousSystemOrganization == "" {
		return "", nil
	}
	return fmt.Sprintf("%d %s", record.AutonomousSystemNumber, record.AutonomousSystemOrganization), nil
}
