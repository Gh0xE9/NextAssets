package passive

import (
	"time"

	"gorm.io/gorm"
)

const (
	PlatformFOFA   = "fofa"
	PlatformHunter = "hunter"
	PlatformQuake  = "quake"

	JobPending    = "pending"
	JobCounting   = "counting"
	JobPulling    = "pulling"
	JobCompleted  = "completed"
	JobFailed     = "failed"
	JobCancelled  = "cancelled"

	MaxPullSize   = 10000
	DefaultPull   = 20
	SampleSize    = 5

	SettingFOFAEmail = "recon.fofa_email"
	SettingFOFAKey   = "recon.fofa_key"
	SettingHunterKey = "recon.hunter_key"
	SettingQuakeKey  = "recon.quake_key"
)

type Job struct {
	ID           uint       `json:"id" gorm:"primaryKey"`
	Name         string     `json:"name" gorm:"size:200"`
	Platforms    string     `json:"platforms" gorm:"size:64"` // comma-separated
	Queries      string     `json:"queries" gorm:"type:text"` // JSON object platform->syntax
	Requested    int        `json:"requested"`
	Actual       int        `json:"actual"`
	Totals       string     `json:"totals" gorm:"type:text"` // JSON object platform->total
	Status       string     `json:"status" gorm:"size:20;index"`
	Error        string     `json:"error" gorm:"type:text"`
	Progress     int        `json:"progress"`
	ProjectID    *uint      `json:"project_id"`
	CreatedAt    time.Time  `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt    time.Time  `json:"updated_at" gorm:"autoUpdateTime"`
	FinishedAt   *time.Time `json:"finished_at"`
}

func (Job) TableName() string { return "passive_jobs" }

type Asset struct {
	ID        uint      `json:"id" gorm:"primaryKey"`
	JobID     uint      `json:"job_id" gorm:"uniqueIndex:uidx_passive_dedup;index:idx_passive_job"`
	Platform  string    `json:"platform" gorm:"size:16;index:idx_passive_job"`
	IP        string    `json:"ip" gorm:"size:64;index:idx_passive_ip"`
	Port      int       `json:"port"`
	Host      string    `json:"host" gorm:"size:255"`
	Domain    string    `json:"domain" gorm:"size:255"`
	URL       string    `json:"url" gorm:"size:512"`
	Title     string    `json:"title" gorm:"size:512"`
	Protocol  string    `json:"protocol" gorm:"size:64"`
	Country   string    `json:"country" gorm:"size:64"`
	City      string    `json:"city" gorm:"size:64"`
	Server    string    `json:"server" gorm:"size:128"`
	Org       string    `json:"org" gorm:"size:255"`
	DedupKey  string    `json:"dedup_key" gorm:"size:255;uniqueIndex:uidx_passive_dedup"`
	RawJSON   string    `json:"raw_json,omitempty" gorm:"type:text"`
	CreatedAt time.Time `json:"created_at" gorm:"autoCreateTime"`
}

func (Asset) TableName() string { return "passive_assets" }

func EnsureTables(db *gorm.DB) error {
	return db.AutoMigrate(&Job{}, &Asset{})
}
