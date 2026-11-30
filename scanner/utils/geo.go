package utils

import (
	"fmt"
	"net"
	"os"
	"strings"
	"sync"

	"github.com/oschwald/geoip2-golang"
)

// geoCityPath/geoASNPath 返回mmdb路径，可通过环境变量覆盖；
// 文件缺失时不致命：地理字段为空/unknown，扫描继续。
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

var (
	geoDB     *geoip2.Reader
	geoDBOnce sync.Once
	asnDB     *geoip2.Reader
	asnDBOnce sync.Once
)

func getGeoDB() (*geoip2.Reader, error) {
	var err error
	geoDBOnce.Do(func() {
		geoDB, err = geoip2.Open(geoCityPath())
		if err != nil {
			// 如果数据库文件不存在或损坏，记录错误但不panic
			fmt.Printf("Warning: cannot open the GeoIP city database: %v\n", err)
			geoDB = nil
		}
	})
	return geoDB, err
}

func getASNDB() (*geoip2.Reader, error) {
	var err error
	asnDBOnce.Do(func() {
		asnDB, err = geoip2.Open(geoASNPath())
		if err != nil {
			// 如果数据库文件不存在或损坏，记录错误但不panic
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

func GetGeoInfo(ipStr string) (*GeoInfo, error) {
	db, err := getGeoDB()
	if err != nil || db == nil {
		// 如果数据库不可用，返回默认的地理信息
		return &GeoInfo{
			Country:     "unknown",
			CountryIcon: "unknown",
			Province:    "unknown",
			CountryEn:   "unknown",
			CountryCode: "unknown",
		}, nil
	}
	ip := net.ParseIP(ipStr)
	record, err := db.City(ip)
	if err != nil {
		// 如果查询失败，返回默认的地理信息
		return &GeoInfo{
			Country:     "unknown",
			CountryIcon: "unknown",
			Province:    "unknown",
			CountryEn:   "unknown",
			CountryCode: "unknown",
		}, nil
	}
	countryCode := strings.ToLower(record.Country.IsoCode)
	province := ""
	if len(record.Subdivisions) > 0 {
		province = record.Subdivisions[0].Names["zh-CN"]
	}
	return &GeoInfo{
		Country:     record.Country.Names["zh-CN"],
		CountryIcon: countryCode,
		Province:    province,
		CountryEn:   record.Country.Names["en"],
		CountryCode: countryCode,
	}, nil
}

func GetASN(ipStr string) (string, error) {
	db, err := getASNDB()
	if err != nil || db == nil {
		// 如果数据库不可用，返回默认的ASN信息
		return "unknown", nil
	}
	ip := net.ParseIP(ipStr)
	record, err := db.ASN(ip)
	if err != nil {
		// 如果查询失败，返回默认的ASN信息
		return "unknown", nil
	}
	return fmt.Sprintf("%d %s", record.AutonomousSystemNumber, record.AutonomousSystemOrganization), nil
}
