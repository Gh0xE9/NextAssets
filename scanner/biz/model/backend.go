package model

import "time"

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

type Vuln struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Request     string `json:"request"`
	Response    string `json:"response"`
	Status      int8   `json:"status"`
	Risk        string `json:"risk"`
}
