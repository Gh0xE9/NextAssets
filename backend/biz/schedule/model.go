package schedule

import (
	"time"

	"gorm.io/gorm"
)

// Schedule is a recurring scan job.
type Schedule struct {
	ID           uint       `json:"id" gorm:"primaryKey"`
	Name         string     `json:"name" gorm:"size:200;not null"`
	Enabled      bool       `json:"enabled" gorm:"index"`
	Kind         string     `json:"kind" gorm:"size:16;not null"` // interval | cron
	IntervalMin  int        `json:"interval_min"`
	CronExpr     string     `json:"cron_expr" gorm:"size:64"`
	Timezone     string     `json:"timezone" gorm:"size:64;default:Asia/Shanghai"`
	TemplateID   *uint      `json:"template_id"`
	ProjectID    *uint      `json:"project_id" gorm:"index"`
	Targets      string     `json:"targets" gorm:"type:text"` // JSON array
	Engine       string     `json:"engine" gorm:"size:32"`
	Params       string     `json:"params" gorm:"type:text"` // JSON TaskParams
	NodeID       *uint      `json:"node_id"`
	Slice        bool       `json:"slice"`
	CreatedBy    uint       `json:"created_by" gorm:"index"`
	LastRunAt    *time.Time `json:"last_run_at"`
	NextRunAt    *time.Time `json:"next_run_at" gorm:"index"`
	LastStatus   string     `json:"last_status" gorm:"size:32"`
	LastError    string     `json:"last_error" gorm:"type:text"`
	LastTaskID   *uint      `json:"last_task_id"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

func (Schedule) TableName() string { return "scan_schedules" }

// Run is one firing of a schedule.
type Run struct {
	ID         uint       `json:"id" gorm:"primaryKey"`
	ScheduleID uint       `json:"schedule_id" gorm:"index"`
	TaskID     *uint      `json:"task_id"`
	Status     string     `json:"status" gorm:"size:32"` // started | success | failed | skipped
	Error      string     `json:"error" gorm:"type:text"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

func (Run) TableName() string { return "scan_schedule_runs" }

// Ensure creates schedule tables.
func Ensure(db *gorm.DB) error {
	return db.AutoMigrate(&Schedule{}, &Run{})
}

// RefreshNext sets NextRunAt from the schedule's kind and timezone, starting from `from`.
func (s *Schedule) RefreshNext(from time.Time) error {
	if !s.Enabled {
		s.NextRunAt = nil
		return nil
	}
	n, err := NextRun(s.Kind, s.IntervalMin, s.CronExpr, s.Timezone, from)
	if err != nil {
		return err
	}
	s.NextRunAt = &n
	return nil
}
