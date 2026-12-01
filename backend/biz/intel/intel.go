package intel

import (
	"time"

	"gorm.io/gorm"
)

// Data providers for enterprise intelligence (ICP filings, equity structure).
const (
	ProviderQCC = "qichacha"
	ProviderTYC = "tianyancha"
)

// Setting keys stored in system_settings; secrets are encrypted at rest and
// never returned to the client in full.
const (
	SettingProvider     = "intel.provider"
	SettingQCCKey       = "intel.qcc_key"
	SettingQCCSecretKey = "intel.qcc_secret_key"
	SettingTYCToken     = "intel.tyc_token"
)

// CacheTTL keeps paid lookups from being re-billed for the same keyword.
const CacheTTL = 24 * time.Hour

// QueryLog is one paid lookup, kept so billing can be reconciled per user.
type QueryLog struct {
	ID        uint      `json:"id" gorm:"primaryKey;autoIncrement;column:id"`
	Kind      string    `json:"kind" gorm:"size:16;index:idx_intel_q_kind;column:kind;comment:icp/equity"`
	Provider  string    `json:"provider" gorm:"size:32;column:provider"`
	Keyword   string    `json:"keyword" gorm:"size:255;column:keyword"`
	Status    string    `json:"status" gorm:"size:16;column:status;comment:ok/error/cached"`
	Count     int       `json:"count" gorm:"default:0;column:count;comment:返回记录数或节点数"`
	Error     string    `json:"error" gorm:"type:text;column:error"`
	UserID    uint      `json:"user_id" gorm:"column:user_id;index:idx_intel_q_user"`
	Username  string    `json:"username" gorm:"size:100;column:username"`
	Duration  int       `json:"duration_ms" gorm:"default:0;column:duration_ms"`
	CreatedAt time.Time `json:"created_at" gorm:"autoCreateTime;column:created_at;index:idx_intel_q_time"`
}

func (QueryLog) TableName() string { return "intel_queries" }

// CacheEntry is the normalized JSON of one lookup, keyed by kind+keyword.
type CacheEntry struct {
	Kind      string    `json:"kind" gorm:"primaryKey;size:16;column:kind"`
	Key       string    `json:"key" gorm:"primaryKey;size:255;column:key"`
	Provider  string    `json:"provider" gorm:"primaryKey;size:32;column:provider"`
	Data      string    `json:"-" gorm:"type:text;column:data"`
	FetchedAt time.Time `json:"fetched_at" gorm:"column:fetched_at"`
	ExpiresAt time.Time `json:"expires_at" gorm:"column:expires_at;index:idx_intel_c_exp"`
}

func (CacheEntry) TableName() string { return "intel_cache" }

func Ensure(db *gorm.DB) error {
	if err := db.AutoMigrate(&QueryLog{}, &CacheEntry{}); err != nil {
		return err
	}
	// Drop rows that are well past their TTL so the table does not grow without bound.
	db.Where("expires_at < ?", time.Now().Add(-7*24*time.Hour)).Delete(&CacheEntry{})
	return nil
}
