package scantpl

import (
	"encoding/json"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/Gh0xE9/NextAssets/backend/biz/scanengine"
	"gorm.io/gorm"
)

// Template is a reusable scan strategy (builtin preset or user-saved).
type Template struct {
	ID          uint      `json:"id" gorm:"primaryKey"`
	Key         string    `json:"key" gorm:"size:64;uniqueIndex"`
	Name        string    `json:"name" gorm:"size:120;not null"`
	Description string    `json:"description" gorm:"size:500"`
	Builtin     bool      `json:"builtin" gorm:"index"`
	OwnerUserID *uint     `json:"owner_user_id,omitempty" gorm:"index"`
	Engine      string    `json:"engine" gorm:"size:64;default:'nextassets'"`
	Ports       string    `json:"ports" gorm:"size:512"`
	Threads     int       `json:"threads"`
	TimeoutSec  int       `json:"timeout_sec"`
	Screenshot  bool      `json:"screenshot"`
	DirScan     bool      `json:"dir_scan"`
	Crawl       bool      `json:"crawl"`
	Brute       bool      `json:"brute"`
	POC         bool      `json:"poc"`
	Slice       bool      `json:"slice"`
	Tags        string    `json:"tags" gorm:"size:255"`
	FscanOpts   string    `json:"fscan_opts" gorm:"type:text"`
	NodePolicy  string    `json:"node_policy" gorm:"size:32;default:'auto'"` // auto | node
	NodeID      *uint     `json:"node_id,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (Template) TableName() string { return "scan_templates" }

// TaskParams converts a template into the params object used by task creation.
func (t Template) TaskParams() node.TaskParams {
	p := node.TaskParams{
		Ports: t.Ports, Threads: t.Threads, Brute: t.Brute, POC: t.POC, Screenshot: t.Screenshot,
		DirScan: t.DirScan, Crawl: t.Crawl, TimeoutSec: t.TimeoutSec, Engine: t.Engine,
	}
	if joined, list, err := scanengine.Normalize(t.Engine, nil); err == nil {
		p.Engine = joined
		p.Engines = list
	}
	if t.Tags != "" {
		var tags []string
		if json.Unmarshal([]byte(t.Tags), &tags) == nil {
			p.Tags = tags
		}
	}
	if t.FscanOpts != "" {
		var opts map[string]string
		if json.Unmarshal([]byte(t.FscanOpts), &opts) == nil {
			p.FscanOpts = opts
		}
	}
	return p
}

// Ensure creates the table and seeds builtin presets. Existing builtin
// rows are refreshed so shipped presets stay current; user rows are left alone.
func Ensure(db *gorm.DB) error {
	if err := db.AutoMigrate(&Template{}); err != nil {
		return err
	}
	for _, p := range builtins() {
		var row Template
		if err := db.Where(`key = ?`, p.Key).First(&row).Error; err != nil {
			if err := db.Create(&p).Error; err != nil {
				return err
			}
			continue
		}
		if !row.Builtin {
			continue
		}
		p.ID = row.ID
		p.CreatedAt = row.CreatedAt
		if err := db.Model(&row).Updates(map[string]any{
			"name": p.Name, "description": p.Description, "engine": p.Engine,
			"ports": p.Ports, "threads": p.Threads, "timeout_sec": p.TimeoutSec,
			"screenshot": p.Screenshot, "dir_scan": p.DirScan, "crawl": p.Crawl,
			"brute": p.Brute, "poc": p.POC, "slice": p.Slice, "node_policy": p.NodePolicy,
		}).Error; err != nil {
			return err
		}
	}
	return nil
}

func builtins() []Template {
	return []Template{
		{
			Key: "common_ports", Builtin: true,
			Name:        "Common ports",
			Description: "Host discovery on widely used service ports. A balanced first pass for a new network or CIDR.",
			Engine:      "nextassets",
			Ports:       "21,22,23,25,53,80,110,135,139,143,443,445,993,995,1433,1521,2049,3306,3389,5432,5900,6379,8000,8080,8443,8888,9200,27017",
			Threads:     200, TimeoutSec: 3600, NodePolicy: "auto",
		},
		{
			Key: "web", Builtin: true,
			Name:        "Web",
			Description: "HTTP/HTTPS ports with screenshots, directory listing and site crawl enabled.",
			Engine:      "nextassets",
			Ports:       "80,443,8000,8008,8080,8081,8443,8888,9000,9090,9443",
			Threads:     200, TimeoutSec: 7200, Screenshot: true, DirScan: true, Crawl: true, NodePolicy: "auto",
		},
		{
			Key: "passive_verify", Builtin: true,
			Name:        "Passive pull, then active verify",
			Description: "Use after a FOFA / Hunter / Quake pull: actively verify the imported hosts on common web ports, with screenshots.",
			Engine:      "nextassets",
			Ports:       "80,443,8080,8443",
			Threads:     150, TimeoutSec: 3600, Screenshot: true, NodePolicy: "auto",
		},
	}
}
