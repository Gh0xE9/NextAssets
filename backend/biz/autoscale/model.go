// Package autoscale keeps a pool of cloud scanner nodes between a minimum and a
// maximum size, replaces nodes whose instances disappear, and lets new nodes
// pick up the tasks that the lost nodes left unfinished.
package autoscale

import (
	"time"

	"gorm.io/gorm"
)

// Policy is the single auto-scaling policy (row id 1). The runtime fields at
// the bottom are written by the controller, not by the API.
type Policy struct {
	ID                 uint   `json:"-" gorm:"primaryKey"`
	Enabled            bool   `json:"enabled"`
	AccountID          uint   `json:"account_id"`
	Region             string `json:"region" gorm:"size:64"`
	HostRule           string `json:"host_rule" gorm:"size:32"`
	MinNodes           int    `json:"min_nodes"`
	MaxNodes           int    `json:"max_nodes"`
	MaxInstances       int    `json:"max_instances" gorm:"comment:hard cap on instances this policy may own"`
	ScaleUpCooldownMin int    `json:"scale_up_cooldown_min"`
	ScaleDownEnabled   bool   `json:"scale_down_enabled"`
	IdleTimeoutMin     int    `json:"idle_timeout_min"`
	ScheduleStart      string `json:"schedule_start" gorm:"size:5;comment:HH:MM, empty = always"`
	ScheduleEnd        string `json:"schedule_end" gorm:"size:5"`

	LastAction    string     `json:"last_action" gorm:"size:255"`
	LastActionAt  *time.Time `json:"last_action_at"`
	LastScaleUpAt *time.Time `json:"last_scale_up_at"`
	LastError     string     `json:"last_error" gorm:"type:text"`
	LastErrorAt   *time.Time `json:"last_error_at"`
	FailCount     int        `json:"fail_count"`
	NextAttemptAt *time.Time `json:"next_attempt_at"`
	UpdatedAt     time.Time  `json:"updated_at" gorm:"autoUpdateTime"`
}

func (Policy) TableName() string { return "autoscale_policies" }

// DefaultPolicy is what a fresh install shows: disabled, one node, cap 3.
func DefaultPolicy() Policy {
	return Policy{ID: 1, MinNodes: 1, MaxNodes: 2, MaxInstances: 3, ScaleUpCooldownMin: 5, IdleTimeoutMin: 30}
}

// Event is one entry in the scaling audit log.
type Event struct {
	ID          uint      `json:"id" gorm:"primaryKey;autoIncrement"`
	CreatedAt   time.Time `json:"created_at" gorm:"autoCreateTime;index"`
	Action      string    `json:"action" gorm:"size:24;index;comment:scale_up/scale_down/replace/lost/error/policy"`
	Count       int       `json:"count"`
	Reason      string    `json:"reason" gorm:"type:text"`
	InstanceIDs string    `json:"instance_ids" gorm:"type:text"`
	NodeIDs     string    `json:"node_ids" gorm:"type:text"`
	Error       string    `json:"error" gorm:"type:text"`
}

func (Event) TableName() string { return "autoscale_events" }

// ManagedNode records a node that the policy created, so the controller only
// ever terminates instances it owns.
type ManagedNode struct {
	NodeID     uint       `json:"node_id" gorm:"primaryKey;autoIncrement:false"`
	AccountID  uint       `json:"account_id" gorm:"index"`
	InstanceID string     `json:"instance_id" gorm:"size:128"`
	Region     string     `json:"region" gorm:"size:64"`
	State      string     `json:"state" gorm:"size:16;index;default:'active';comment:active/terminated/lost"`
	CreatedAt  time.Time  `json:"created_at" gorm:"autoCreateTime"`
	LastBusyAt *time.Time `json:"last_busy_at"`
	EndedAt    *time.Time `json:"ended_at"`
}

func (ManagedNode) TableName() string { return "autoscale_nodes" }

// Ensure creates or migrates the auto-scaling tables.
func Ensure(db *gorm.DB) error {
	return db.AutoMigrate(&Policy{}, &Event{}, &ManagedNode{})
}

// Load returns the stored policy or the default one.
func Load(db *gorm.DB) Policy {
	var p Policy
	if err := db.First(&p, 1).Error; err != nil {
		return DefaultPolicy()
	}
	return p
}
