package model

type SSLCertAssets struct {
	ID       int64 `json:"id" gorm:"primaryKey;autoIncrement;column:id"`
	SSLID    int64 `json:"ssl_id" gorm:"not null;column:ssl_id;index:ssl_id"`
	AssetsID int64 `json:"assets_id" gorm:"not null;column:assets_id;index:assets_id"`
}

// TableName 指定表名
func (SSLCertAssets) TableName() string {
	return "sslcert_assets"
}
