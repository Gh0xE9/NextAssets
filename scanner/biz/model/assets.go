package model

import (
	"database/sql"
	"time"
)

type Assets struct {
	ID          uint           `gorm:"primaryKey;column:id"`
	Domain      sql.NullString `gorm:"type:varchar(255);column:domain"`
	IP          string         `gorm:"type:varchar(45);index;not null;column:ip"`
	Hash        string         `gorm:"type:char(32);uniqueIndex;not null;column:hash"`
	Context     sql.NullString `gorm:"type:text;column:context"`
	Status      int            `gorm:"default:1;column:status"`
	CreateTime  time.Time      `gorm:"autoCreateTime;column:create_time"`
	UpdateTime  time.Time      `gorm:"autoUpdateTime;column:update_time"`
	Country     string         `gorm:"type:varchar(255);column:country"`
	CountryIcon string         `gorm:"type:varchar(128);column:country_icon"`
	Province    string         `gorm:"type:varchar(255);column:province"`
	CountryEn   string         `gorm:"type:varchar(255);column:country_en"`
	CountryCode string         `gorm:"type:varchar(16);column:country_code"`
	Tags        string         `gorm:"type:varchar(500);column:tags"`
}

// TableName 指定表名
func (Assets) TableName() string {
	return "assets"
}

// Tags 标签表
type Tags struct {
	ID         uint      `gorm:"primaryKey;column:id"`
	Name       string    `gorm:"type:varchar(100);uniqueIndex;column:name"`
	Count      int64     `gorm:"default:0;column:count"`
	CreateTime time.Time `gorm:"autoCreateTime;column:create_time"`
	UpdateTime time.Time `gorm:"autoUpdateTime;column:update_time"`
}

func (Tags) TableName() string { return "tags" }

// AssetsTags 资产-标签多对多表
type AssetsTags struct {
	ID       uint `gorm:"primaryKey;column:id"`
	AssetsID uint `gorm:"column:assets_id"`
	TagsID   uint `gorm:"column:tags_id"`
	Count    int  `gorm:"column:count"`
}

func (AssetsTags) TableName() string { return "assets_tags" }

type AssetDetail struct {
	IP          string      `json:"ip"`
	Port        int         `json:"port"`
	Type        string      `json:"type"`
	Service     string      `json:"service"`
	Icon        string      `json:"icon,omitempty"`
	Title       string      `json:"title,omitempty"`
	Info        string      `json:"info,omitempty"`
	Filings     string      `json:"filings,omitempty"`
	Components  []Component `json:"components,omitempty"`
	Finger      string      `json:"finger,omitempty"`
	JSInfo      []string    `json:"jsinfo,omitempty"`
	URL         []string    `json:"url,omitempty"`
	Country     string      `json:"country,omitempty"`
	CountryIcon string      `json:"country_icon,omitempty"`
	Province    string      `json:"province,omitempty"`
	CountryEn   string      `json:"country_en,omitempty"`
	CountryCode string      `json:"country_code,omitempty"`
	Asn         string      `json:"asn,omitempty"`
	Request     string      `json:"request,omitempty"`
	Response    string      `json:"response,omitempty"`
	Cert        string      `json:"cert,omitempty"`
	Screenshot  string      `json:"screenshot,omitempty"`
	Secret      []string    `json:"secret,omitempty"`
}

type Component struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Icon    string `json:"icon"`
}

type AssetsResult struct {
	Assets []AssetDetail `json:"assets"`
}
