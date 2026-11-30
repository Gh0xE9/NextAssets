package model

import "time"

type Asset struct {
	ID          int64     `json:"id" gorm:"primaryKey;autoIncrement;column:id;comment:主键，自增ID"`
	Domain      string    `json:"domain" gorm:"size:255;column:domain;index:idx_assets_domain"`
	IP          string    `json:"ip" gorm:"size:45;not null;column:ip;index:idx_assets_ip"`
	Tags        string    `json:"tags" gorm:"size:255;column:tags"`
	Hash        string    `json:"hash" gorm:"size:32;unique;column:hash;index:idx_assets_hash"`
	Context     string    `json:"context" gorm:"type:text;column:context"`
	Status      int8      `json:"status" gorm:"default:1;column:status;index:idx_assets_status"`
	CreateTime  time.Time `json:"create_time" gorm:"autoCreateTime;column:create_time;index:idx_assets_create_time"`
	UpdateTime  time.Time `json:"update_time" gorm:"autoUpdateTime;column:update_time;index:idx_assets_update_time"`
	Country     string    `json:"country" gorm:"size:255;column:country"`
	CountryIcon string    `json:"country_icon" gorm:"size:50;column:country_icon"`
	Province    string    `json:"province" gorm:"size:255;column:province"`
	CountryEn   string    `json:"country_en" gorm:"size:255;column:country_en"`
	CountryCode string    `json:"country_code" gorm:"size:10;column:country_code;index:idx_assets_country_code"`
	Note        string    `json:"note" gorm:"type:text;column:note;comment:人工备注,扫描更新时保留"`
	IPInt       uint64    `json:"ip_int" gorm:"-"` // 生成列，不由GORM管理
}

// TableName 指定表名
func (Asset) TableName() string {
	return "assets"
}
