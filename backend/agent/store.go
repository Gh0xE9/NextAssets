package agent

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"gorm.io/gorm"
)

// Session is one assistant conversation owned by one console user.
type Session struct {
	ID            uint       `json:"id" gorm:"primaryKey"`
	SessionKey    string     `json:"session_key" gorm:"size:64;uniqueIndex"`
	UserID        uint       `json:"-" gorm:"index"`
	Title         string     `json:"title" gorm:"size:100"`
	LastMessageAt *time.Time `json:"last_message_at"`
	CreatedAt     time.Time  `json:"created_at"`
}

func (Session) TableName() string { return "ai_agent_sessions" }

// StoredMessage is the model transcript. It never contains raw secrets:
// user text is scrubbed, model tool arguments with secret values are refused
// before they are stored, and tool results are redacted.
type StoredMessage struct {
	ID         uint      `json:"id" gorm:"primaryKey"`
	SessionKey string    `json:"-" gorm:"size:64;index"`
	Role       string    `json:"role" gorm:"size:16"`
	Content    string    `json:"content" gorm:"type:text"`
	ToolCalls  string    `json:"-" gorm:"type:text"`
	ToolCallID string    `json:"-" gorm:"size:128"`
	ToolName   string    `json:"-" gorm:"size:128"`
	Status     string    `json:"-" gorm:"size:32"`
	CreatedAt  time.Time `json:"created_at"`
}

func (StoredMessage) TableName() string { return "ai_agent_messages" }

// Action is a tool call waiting for the user: a confirm card or a
// secure-input card. Args holds model-authored arguments only (never
// secrets); submitted secret values are not stored anywhere in this table.
type Action struct {
	ID         uint       `json:"-" gorm:"primaryKey"`
	ActionKey  string     `json:"id" gorm:"size:64;uniqueIndex"`
	SessionKey string     `json:"-" gorm:"size:64;index"`
	UserID     uint       `json:"-" gorm:"index"`
	Kind       string     `json:"kind" gorm:"size:16"`
	ToolCallID string     `json:"tool_call_id" gorm:"size:128"`
	ToolName   string     `json:"tool" gorm:"size:128"`
	Args       string     `json:"-" gorm:"type:text"`
	Form       string     `json:"form,omitempty" gorm:"size:64"`
	Reason     string     `json:"reason,omitempty" gorm:"size:64"`
	State      string     `json:"state" gorm:"size:16;index"`
	CreatedAt  time.Time  `json:"created_at"`
	ResolvedAt *time.Time `json:"resolved_at,omitempty"`
}

func (Action) TableName() string { return "ai_agent_actions" }

// Audit records every tool call the assistant made or attempted.
type Audit struct {
	ID         uint      `json:"id" gorm:"primaryKey"`
	UserID     uint      `json:"user_id" gorm:"index"`
	Username   string    `json:"username" gorm:"size:64;index"`
	Role       string    `json:"role" gorm:"size:16"`
	SessionKey string    `json:"session_key" gorm:"size:64;index"`
	Tool       string    `json:"tool" gorm:"size:128;index"`
	Args       string    `json:"args" gorm:"type:text"`
	Gate       string    `json:"gate" gorm:"size:16"`
	Decision   string    `json:"decision" gorm:"size:16"`
	Status     string    `json:"status" gorm:"size:16"`
	Result     string    `json:"result" gorm:"type:text"`
	DurationMs int64     `json:"duration_ms"`
	CreatedAt  time.Time `json:"created_at" gorm:"index"`
}

func (Audit) TableName() string { return "ai_tool_audits" }

func Ensure(db *gorm.DB) error {
	return db.AutoMigrate(&Session{}, &StoredMessage{}, &Action{}, &Audit{})
}

func newKey(prefix string) string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}
