package model

type VulnAssets struct {
	ID       int64 `json:"id" gorm:"primaryKey;autoIncrement;column:id"`
	VulnID   int64 `json:"vuln_id" gorm:"not null;column:vuln_id;index:vuln_id"`
	AssetsID int64 `json:"assets_id" gorm:"not null;column:assets_id;index:assets_id"`
}

// TableName 指定表名
func (VulnAssets) TableName() string {
	return "vuln_assets"
}
