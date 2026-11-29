package model

type SSLCert struct {
	ID      int64  `json:"id" gorm:"primaryKey;autoIncrement;column:id;comment:主键，自增ID"`
	SSLCert string `json:"ssl_cert" gorm:"type:text;not null;column:ssl_cert;comment:完整SSL证书内容（PEM格式）"`
}

// TableName 指定表名
func (SSLCert) TableName() string {
	return "ssl_cert"
}
