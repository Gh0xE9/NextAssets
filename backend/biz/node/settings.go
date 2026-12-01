package node

import (
	"encoding/json"
	"time"

	"gorm.io/gorm"
)

type SystemSetting struct {
	Key       string    `json:"key" gorm:"primaryKey;size:100;column:key"`
	Value     string    `json:"value" gorm:"type:text;column:value"`
	UpdatedAt time.Time `json:"updated_at" gorm:"autoUpdateTime;column:updated_at"`
}

func (SystemSetting) TableName() string { return "system_settings" }

var settingDefaults = map[string]string{

	"cloud.secret_id":         "",
	"cloud.secret_key":        "",
	"cloud.region":            "ap-guangzhou",
	"cloud.instance_type":     "S5.MEDIUM4",
	"cloud.image_id":          "",
	"cloud.vpc_id":            "",
	"cloud.security_group_id": "",

	"scanner.image":            "nextassets-scanner:latest",
	"scanner.image_url":        "",
	"platform.public_nats_url": "",

	"ai.enabled":   "false",
	"ai.api_base":  "https://api.openai.com/v1",
	"ai.api_key":   "",
	"ai.model":     "gpt-4o-mini",
	"ai.provider":  "openai_compatible",
	"ai.max_steps": "12",

	"scan.default_ports":      "",
	"scan.default_threads":    "200",
	"scan.default_timeout":    "3600",
	"scan.default_screenshot": "false",

	"scan.retry_max":         "2",
	"scan.retry_backoff_sec": "30",
	"scan.auto_resume":       "true",

	"notify.enabled": "false",
	"notify.events":  "new_port,offline,title_change,online,task_completed,task_failed,node_offline,new_vuln,cert_expiry,critical_port",
	"notify.lang":    "zh",

	"watch.enabled":              "true",
	"watch.interval_min":         "60",
	"watch.cert_windows":         "30,14,7",
	"watch.critical_ports":       "21,22,23,25,110,143,445,1433,1521,2049,2375,2376,3306,3389,5432,5900,6379,9200,11211,27017",
	"watch.alert_cooldown_hours": "24",

	"aws.access_key_id":       "",
	"aws.secret_access_key":   "",
	"aws.regions":             "us-east-1",
	"aws.endpoint":            "",
	"aws.include_private":     "false",
	"notify.dingtalk_webhook": "",
	"notify.dingtalk_secret":  "",
	"notify.feishu_webhook":   "",
	"notify.feishu_secret":    "",
	"notify.wecom_webhook":    "",
	"notify.webhook_url":      "",
	"notify.webhook_secret":   "",

	"recon.fofa_email": "",
	"recon.fofa_key":   "",
	"recon.hunter_key": "",
	"recon.quake_key":  "",

	"intel.provider":       "qichacha",
	"intel.qcc_key":        "",
	"intel.qcc_secret_key": "",
	"intel.tyc_token":      "",
}

func GetSetting(db *gorm.DB, key string) string {
	var s SystemSetting
	if err := db.Where(`"key" = ?`, key).First(&s).Error; err == nil && s.Value != "" {
		return decryptValue(key, s.Value)
	}
	return settingDefaults[key]
}

func GetSettings(db *gorm.DB) map[string]string {
	out := make(map[string]string, len(settingDefaults))
	for k, v := range settingDefaults {
		out[k] = v
	}
	var rows []SystemSetting
	if err := db.Find(&rows).Error; err == nil {
		for _, r := range rows {
			out[r.Key] = decryptValue(r.Key, r.Value)
		}
	}
	return out
}

func SaveSettings(db *gorm.DB, kv map[string]string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for k, v := range kv {
			v = encryptValue(k, v)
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

func GetSettingsJSON(db *gorm.DB) ([]byte, error) {
	return json.Marshal(GetSettings(db))
}
