package scanner

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/scanner/biz/model"
	"github.com/Gh0xE9/NextAssets/scanner/config"
	"github.com/Gh0xE9/NextAssets/scanner/utils"

	"gorm.io/gorm"
)

// Sink 是扫描管线的输出接口：端口扫描、HTTP探测、截图、GeoIP等结果
// 通过该接口输出，而不是直接写MySQL。CLI模式使用DBSink（原有行为），
// agent模式使用NATS Sink。
type Sink interface {
	Asset(a model.Asset) error
	Vuln(v model.Vuln) error
	Log(msg string) error
}

// DBSink 将结果直接写入数据库（保持原有CLI行为）。
type DBSink struct {
	DB  *gorm.DB
	Tag string
}

func (s *DBSink) Asset(a model.Asset) error {
	var asset model.Assets
	err := s.DB.Where("hash = ?", a.Hash).First(&asset).Error
	contextJSON := a.Context
	if errors.Is(err, gorm.ErrRecordNotFound) {
		asset = model.Assets{
			IP:     a.IP,
			Hash:   a.Hash,
			Domain: sql.NullString{String: a.Domain, Valid: a.Domain != ""},
			Context: sql.NullString{
				String: contextJSON,
				Valid:  contextJSON != "",
			},
			Status:      0,
			Country:     a.Country,
			CountryIcon: a.CountryIcon,
			Province:    a.Province,
			CountryEn:   a.CountryEn,
			CountryCode: a.CountryCode,
			Tags:        a.Tags,
		}
		if err := s.DB.Create(&asset).Error; err != nil {
			return fmt.Errorf("创建资产失败: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("查询资产失败: %w", err)
	} else {
		asset.Context = sql.NullString{String: contextJSON, Valid: contextJSON != ""}
		asset.Status = 0
		asset.Country = a.Country
		asset.CountryIcon = a.CountryIcon
		asset.Province = a.Province
		asset.CountryEn = a.CountryEn
		asset.CountryCode = a.CountryCode
		asset.Domain = sql.NullString{String: a.Domain, Valid: a.Domain != ""}
		asset.Tags = a.Tags
		if err := s.DB.Save(&asset).Error; err != nil {
			return fmt.Errorf("更新资产失败: %w", err)
		}
	}

	// 标签关联（与原有逻辑保持一致）
	tag := s.Tag
	if tag == "" {
		log.Printf("资产 %s:%s 扫描数据保存成功（资产ID: %d，域名: %s）", a.IP, a.Domain, asset.ID, a.Domain)
		return nil
	}
	tagName := strings.TrimSpace(tag)
	if tagName == "" {
		return nil
	}
	var tagModel model.Tags
	err = s.DB.Where("name = ?", tagName).First(&tagModel).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		tagModel = model.Tags{Name: tagName, Count: 1}
		s.DB.Create(&tagModel)
	}
	tagID := tagModel.ID
	var at model.AssetsTags
	err = s.DB.Where("assets_id = ? AND tags_id = ?", asset.ID, tagID).First(&at).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		at = model.AssetsTags{AssetsID: asset.ID, TagsID: tagID, Count: 1}
		s.DB.Create(&at)
		s.DB.Model(&model.Tags{}).Where("id = ?", tagID).Update("count", gorm.Expr("count + 1"))
	} else {
		s.DB.Model(&at).Update("count", at.Count+1)
	}
	log.Printf("资产 %s 扫描数据保存成功（资产ID: %d，域名: %s，标签: %s）", a.IP, asset.ID, a.Domain, tag)
	return nil
}

func (s *DBSink) Vuln(v model.Vuln) error {
	return s.DB.Create(&v).Error
}

func (s *DBSink) Log(msg string) error {
	log.Println(msg)
	return nil
}

// probeTarget 是共享的扫描管线：端口扫描 -> 服务识别(HTTP探测/截图) -> GeoIP/ASN -> 反向解析。
// 返回每个开放端口的详细结果、地理信息、ASN和(可能经反向解析得到的)域名。
func probeTarget(ip string, domain string, ports string) (portDetails []model.AssetDetail, geo *utils.GeoInfo, asn string, resolvedDomain string) {
	portList := config.ParsePortsFromString(ports)
	openPorts := ScanPorts(ip, portList, 2*time.Second, 20, 20*time.Millisecond)
	log.Printf("[端口扫描] %s 开放端口: %v", ip, openPorts)

	for _, p := range openPorts {
		log.Printf("[端口扫描] 识别服务: %s:%d", ip, p)
		var service, title, icon, info string
		var jsinfo, urlinfo, secret []string
		var cert, screenshot string

		// 如果有域名信息，优先使用域名进行服务检测和截图
		var request string
		if domain != "" {
			service, title, icon, info, jsinfo, urlinfo, secret, cert, screenshot, request = detectServiceWithDomain(ip, domain, p)
		} else {
			service, title, icon, info, jsinfo, urlinfo, secret, cert, screenshot, request = detectService(ip, p)
		}

		response := info
		if service == "" && title == "" && icon == "" && info == "" && len(jsinfo) == 0 && len(urlinfo) == 0 && len(secret) == 0 {
			if ok, sshBanner := detectSSHService(ip, p, 2*time.Second); ok {
				service = "ssh"
				info = sshBanner
				response = sshBanner
			}
		}
		portDetails = append(portDetails, model.AssetDetail{
			IP:         ip,
			Port:       p,
			Type:       service,
			Service:    service,
			Title:      title,
			Icon:       icon,
			Info:       info,
			Finger:     "待扩展",
			JSInfo:     jsinfo,
			URL:        urlinfo,
			Request:    request,
			Response:   response,
			Cert:       cert,
			Screenshot: screenshot,
			Secret:     secret,
		})
	}

	geo, _ = utils.GetGeoInfo(ip)
	asn, _ = utils.GetASN(ip)
	if geo == nil {
		geo = &utils.GeoInfo{}
	}
	if asn == "" {
		asn = "unknown"
	}

	// 如果没有提供域名，尝试反向解析
	resolvedDomain = domain
	if resolvedDomain == "" {
		names, err := net.LookupAddr(ip)
		if err == nil && len(names) > 0 {
			resolvedDomain = strings.TrimSuffix(names[0], ".")
		}
	}
	return
}

// mapDetailToAsset 将扫描器的AssetDetail映射为后端资产模型(model.Asset)，
// 字段名与后端 biz/model/asset.go 的json tag完全一致。
// 完整的探测详情(标题/组件/截图/证书等)序列化到context字段（后端为text列）。
func mapDetailToAsset(detail model.AssetDetail, geo *utils.GeoInfo, asn string, domain string, tag string) (model.Asset, error) {
	if detail.Asn == "" {
		detail.Asn = asn
	}
	if detail.Country == "" && geo != nil {
		detail.Country = geo.Country
		detail.CountryIcon = geo.CountryIcon
		detail.Province = geo.Province
		detail.CountryEn = geo.CountryEn
		detail.CountryCode = geo.CountryCode
	}
	contextJSON, err := json.Marshal(detail)
	if err != nil {
		return model.Asset{}, fmt.Errorf("序列化资产详情失败: %w", err)
	}
	return model.Asset{
		Domain:      domain,
		IP:          detail.IP,
		Tags:        tag,
		Hash:        utils.GenerateHash(fmt.Sprintf("%s:%d", detail.IP, detail.Port)),
		Context:     string(contextJSON),
		Status:      1,
		Country:     geoCountry(geo),
		CountryIcon: geoIcon(geo),
		Province:    geoProvince(geo),
		CountryEn:   geoEn(geo),
		CountryCode: geoCode(geo),
	}, nil
}

func geoCountry(g *utils.GeoInfo) string {
	if g == nil {
		return ""
	}
	return g.Country
}
func geoIcon(g *utils.GeoInfo) string {
	if g == nil {
		return ""
	}
	return g.CountryIcon
}
func geoProvince(g *utils.GeoInfo) string {
	if g == nil {
		return ""
	}
	return g.Province
}
func geoEn(g *utils.GeoInfo) string {
	if g == nil {
		return ""
	}
	return g.CountryEn
}
func geoCode(g *utils.GeoInfo) string {
	if g == nil {
		return ""
	}
	return g.CountryCode
}

// ScanSingleWithSink 通过Sink输出扫描单个IP（agent模式使用）。
func ScanSingleWithSink(sink Sink, ip string, domain string, ports string, tag string) (int, error) {
	sink.Log(fmt.Sprintf("开始探测 %s (端口: %s)", ip, ports))
	portDetails, geo, asn, resolvedDomain := probeTarget(ip, domain, ports)
	count := 0
	for _, detail := range portDetails {
		asset, err := mapDetailToAsset(detail, geo, asn, resolvedDomain, tag)
		if err != nil {
			return count, err
		}
		if err := sink.Asset(asset); err != nil {
			return count, err
		}
		count++
		// 实时日志:每个端口发现即推送
		svc := detail.Service
		if svc == "" {
			svc = detail.Type
		}
		sink.Log(fmt.Sprintf("[端口开放] %s:%d %s %s", ip, detail.Port, svc, detail.Title))
	}
	if count == 0 {
		sink.Log(fmt.Sprintf("%s 无开放端口", ip))
	}
	return count, nil
}
