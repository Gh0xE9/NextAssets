package node

import (
	"encoding/json"
	"time"

	"gorm.io/gorm"
)

// SystemSetting 系统配置（key-value，前端「系统设置」页可读写）
type SystemSetting struct {
	Key       string    `json:"key" gorm:"primaryKey;size:100;column:key"`
	Value     string    `json:"value" gorm:"type:text;column:value"`
	UpdatedAt time.Time `json:"updated_at" gorm:"autoUpdateTime;column:updated_at"`
}

func (SystemSetting) TableName() string { return "system_settings" }

// 设置项默认值（数据库中没有对应行时返回这些值）
var settingDefaults = map[string]string{
	// 腾讯云弹性节点
	"cloud.secret_id":        "",
	"cloud.secret_key":       "",
	"cloud.region":           "ap-guangzhou",
	"cloud.instance_type":    "S5.MEDIUM4",
	"cloud.image_id":         "img-l8ogq96v",
	"cloud.vpc_id":           "",
	"cloud.security_group_id": "",
	// 扫描节点
	"scanner.image":            "gh0xe9/nextassets-scanner:latest",
	"platform.public_nats_url": "",
	// AI 助手(OpenAI 兼容接口)
	"ai.enabled":    "false",
	"ai.api_base":   "https://api.openai.com/v1",
	"ai.api_key":    "",
	"ai.model":      "gpt-4o-mini",
	// 默认扫描参数
	"scan.default_ports":      "1-65535",
	"scan.default_threads":    "100",
	"scan.default_timeout":    "3600",
	"scan.default_screenshot": "true",
}

// GetSetting 读取单个配置项
func GetSetting(db *gorm.DB, key string) string {
	var s SystemSetting
	if err := db.Where(`"key" = ?`, key).First(&s).Error; err == nil && s.Value != "" {
		return s.Value
	}
	return settingDefaults[key]
}

// GetSettings 读取全部配置项（含默认值）
func GetSettings(db *gorm.DB) map[string]string {
	out := make(map[string]string, len(settingDefaults))
	for k, v := range settingDefaults {
		out[k] = v
	}
	var rows []SystemSetting
	if err := db.Find(&rows).Error; err == nil {
		for _, r := range rows {
			out[r.Key] = r.Value
		}
	}
	return out
}

// SaveSettings 批量写入配置项
func SaveSettings(db *gorm.DB, kv map[string]string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for k, v := range kv {
			s := SystemSetting{Key: k, Value: v}
			if err := tx.Where(SystemSetting{Key: k}).
				Assign(SystemSetting{Value: v}).
				FirstOrCreate(&s).Error; err != nil {
				return err
			}
			if s.Value != v {
				s.Value = v
				if err := tx.Model(&SystemSetting{}).Where(`"key" = ?`, k).Update("value", v).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// GetSettingsJSON 便捷方法：marshal 为 JSON
func GetSettingsJSON(db *gorm.DB) ([]byte, error) {
	return json.Marshal(GetSettings(db))
}
