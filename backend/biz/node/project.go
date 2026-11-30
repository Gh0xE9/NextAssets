package node

import "time"

// Project 项目（用于对扫描任务分组）
type Project struct {
	ID          uint   `json:"id" gorm:"primaryKey;autoIncrement;column:id"`
	Name        string `json:"name" gorm:"size:100;not null;uniqueIndex;column:name"`
	Description string `json:"description" gorm:"type:text;column:description"`
	// 定时复扫(资产变化监控)
	MonitorEnabled     bool       `json:"monitor_enabled" gorm:"default:false;column:monitor_enabled"`
	MonitorIntervalMin int        `json:"monitor_interval_min" gorm:"default:1440;column:monitor_interval_min"`
	MonitorTargets     string     `json:"monitor_targets" gorm:"type:text;column:monitor_targets;comment:JSON 数组"`
	MonitorPorts       string     `json:"monitor_ports" gorm:"size:2000;column:monitor_ports"`
	MonitorSlice       bool       `json:"monitor_slice" gorm:"default:false;column:monitor_slice"`
	MonitorLastRun     *time.Time `json:"monitor_last_run" gorm:"column:monitor_last_run"`
	MonitorNextRun     *time.Time `json:"monitor_next_run" gorm:"column:monitor_next_run"`
	CreatedAt          time.Time  `json:"created_at" gorm:"autoCreateTime;column:created_at"`
	UpdatedAt          time.Time  `json:"updated_at" gorm:"autoUpdateTime;column:updated_at"`
}

func (Project) TableName() string { return "projects" }
