package model

import "time"

// Asset 镜像后端(nextassets_backend) biz/model/asset.go 的资产模型，
// JSON字段名与后端完全一致，用于agent模式下通过NATS上报资产。
// 注意与本地GORM模型 Assets 区分：Assets 用于CLI模式直接写库。
type Asset struct {
	ID          int64     `json:"id"`
	Domain      string    `json:"domain"`
	IP          string    `json:"ip"`
	Tags        string    `json:"tags"`
	Hash        string    `json:"hash"`
	Context     string    `json:"context"`
	Status      int8      `json:"status"`
	CreateTime  time.Time `json:"create_time"`
	UpdateTime  time.Time `json:"update_time"`
	Country     string    `json:"country"`
	CountryIcon string    `json:"country_icon"`
	Province    string    `json:"province"`
	CountryEn   string    `json:"country_en"`
	CountryCode string    `json:"country_code"`
	IPInt       uint64    `json:"ip_int"`
}

// Vuln 镜像后端 biz/model/vuln.go 的漏洞模型，JSON字段名与后端一致。
type Vuln struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Request     string `json:"request"`
	Response    string `json:"response"`
	Status      int8   `json:"status"`
	Risk        string `json:"risk"`
}
