package model

type VulnAssets struct {
	ID       int64 `json:"id" gorm:"primaryKey;autoIncrement;column:id"`
	VulnID   int64 `json:"vuln_id" gorm:"not null;column:vuln_id;uniqueIndex:idx_vuln_asset,priority:1"`
	AssetsID int64 `json:"assets_id" gorm:"not null;column:assets_id;uniqueIndex:idx_vuln_asset,priority:2"`
}

func (VulnAssets) TableName() string {
	return "vuln_assets"
}
