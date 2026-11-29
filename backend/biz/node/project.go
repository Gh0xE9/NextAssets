package node

import "time"

// Project 项目（用于对扫描任务分组）
type Project struct {
	ID          uint      `json:"id" gorm:"primaryKey;autoIncrement;column:id"`
	Name        string    `json:"name" gorm:"size:100;not null;uniqueIndex;column:name"`
	Description string    `json:"description" gorm:"type:text;column:description"`
	CreatedAt   time.Time `json:"created_at" gorm:"autoCreateTime;column:created_at"`
	UpdatedAt   time.Time `json:"updated_at" gorm:"autoUpdateTime;column:updated_at"`
}

func (Project) TableName() string { return "projects" }
