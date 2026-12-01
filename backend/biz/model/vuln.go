package model

type Vuln struct {
	ID          int64  `json:"id" gorm:"primaryKey;autoIncrement;column:id;comment:主键，自增ID"`
	Name        string `json:"name" gorm:"size:255;not null;column:name;comment:漏洞名称"`
	Description string `json:"description" gorm:"type:text;column:description;comment:漏洞描述"`
	Request     string `json:"request" gorm:"type:text;column:request;comment:请求包内容"`
	Response    string `json:"response" gorm:"type:text;column:response;comment:响应包内容"`
	Status      int8   `json:"status" gorm:"default:1;column:status;comment:漏洞状态：0=验证成功，1=验证中，2=验证失败"`
	Risk        string `json:"risk" gorm:"size:50;column:risk;comment:风险等级（高、中、低）"`
	Fingerprint string `json:"fingerprint,omitempty" gorm:"size:64;index:idx_vuln_fp;column:fingerprint"`
}

func (Vuln) TableName() string {
	return "vuln"
}
