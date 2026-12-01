package node

import (
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/fingerprint"
	"github.com/Gh0xE9/NextAssets/backend/biz/nuclei"
	"gorm.io/gorm"
)

type ScannerNode struct {
	ID             uint       `json:"id" gorm:"primaryKey;autoIncrement;column:id"`
	Name           string     `json:"name" gorm:"size:100;not null;column:name"`
	Token          string     `json:"-" gorm:"size:64;not null;column:token;uniqueIndex;comment:SHA-256(token),明文只在创建/重置时返回一次"`
	Status         string     `json:"status" gorm:"size:20;default:'unknown';column:status;comment:online/offline/unknown"`
	Region         string     `json:"region" gorm:"size:100;column:region"`
	Version        string     `json:"version" gorm:"size:64;column:version"`
	IP             string     `json:"ip" gorm:"size:45;column:ip"`
	Hostname       string     `json:"hostname" gorm:"size:255;column:hostname;comment:节点心跳上报的主机名(不覆盖用户设置的名称)"`
	MaxTasks       int        `json:"max_tasks" gorm:"default:0;column:max_tasks"`
	Engines        string     `json:"engines" gorm:"size:100;column:engines"`
	Remark         string     `json:"remark" gorm:"size:500;column:remark"`
	CloudAccountID uint       `json:"cloud_account_id,omitempty" gorm:"column:cloud_account_id;index:idx_node_cloud_acct"`
	CloudProvider  string     `json:"cloud_provider,omitempty" gorm:"size:32;column:cloud_provider"`
	InstanceID     string     `json:"instance_id,omitempty" gorm:"size:128;column:instance_id"`
	ActiveTasks    int        `json:"active_tasks" gorm:"default:0;column:active_tasks"`
	LastHeartbeat  *time.Time `json:"last_heartbeat" gorm:"column:last_heartbeat"`
	DisabledAt     *time.Time `json:"disabled_at,omitempty" gorm:"column:disabled_at;index:idx_node_disabled"`
	ArchivedAt     *time.Time `json:"archived_at,omitempty" gorm:"column:archived_at;index:idx_node_archived"`
	CreatedAt      time.Time  `json:"created_at" gorm:"autoCreateTime;column:created_at"`
	UpdatedAt      time.Time  `json:"updated_at" gorm:"autoUpdateTime;column:updated_at"`
}

func (ScannerNode) TableName() string { return "scanner_nodes" }

type ScanTask struct {
	ID            uint       `json:"id" gorm:"primaryKey;autoIncrement;column:id"`
	Name          string     `json:"name" gorm:"size:200;column:name"`
	NodeID        *uint      `json:"node_id" gorm:"column:node_id;comment:null=自动分配第一个在线节点"`
	Engine        string     `json:"engine" gorm:"size:64;default:'nextassets';column:engine;comment:comma-separated: nextassets,fscan"`
	Targets       string     `json:"targets" gorm:"type:text;column:targets;comment:JSON数组字符串"`
	Params        string     `json:"params" gorm:"type:text;column:params;comment:JSON:ports,threads,brute,tags,screenshot,timeout_sec,engine,engines,fscan_opts"`
	ProjectID     *uint      `json:"project_id" gorm:"column:project_id;comment:所属项目，删除项目后保留原值（无外键约束）"`
	Status        string     `json:"status" gorm:"size:20;default:'pending';column:status;comment:pending/dispatched/running/pausing/paused/interrupted/retry_wait/completed/failed/cancelled"`
	Progress      int        `json:"progress" gorm:"default:0;column:progress"`
	ResultSummary string     `json:"result_summary" gorm:"type:text;column:result_summary"`
	Error         string     `json:"error" gorm:"type:text;column:error"`
	Attempt       int        `json:"attempt" gorm:"default:1;column:attempt;comment:第几次执行,暂停恢复/重试时递增,旧执行的结果被丢弃"`
	Checkpoint    string     `json:"-" gorm:"type:text;column:checkpoint;comment:已完成目标键的 JSON 数组(断点续扫)"`
	DoneTargets   int        `json:"done_targets" gorm:"default:0;column:done_targets"`
	RetryCount    int        `json:"retry_count" gorm:"default:0;column:retry_count"`
	NextRetryAt   *time.Time `json:"next_retry_at" gorm:"column:next_retry_at"`
	Source        string     `json:"source" gorm:"size:16;default:'manual';column:source;comment:manual/monitor/rescan"`
	CreatedAt     time.Time  `json:"created_at" gorm:"autoCreateTime;column:created_at"`
	StartedAt     *time.Time `json:"started_at" gorm:"column:started_at"`
	FinishedAt    *time.Time `json:"finished_at" gorm:"column:finished_at"`
	UpdatedAt     time.Time  `json:"updated_at" gorm:"autoUpdateTime;column:updated_at"`
}

func (ScanTask) TableName() string { return "scan_tasks" }

type AssetTask struct {
	ID        uint      `json:"id" gorm:"primaryKey;autoIncrement"`
	AssetID   int64     `json:"asset_id" gorm:"index:idx_at_asset"`
	TaskID    uint      `json:"task_id" gorm:"index:idx_at_task"`
	ProjectID *uint     `json:"project_id" gorm:"index:idx_at_project"`
	FirstSeen time.Time `json:"first_seen" gorm:"autoCreateTime"`
	LastSeen  time.Time `json:"last_seen" gorm:"autoUpdateTime"`
}

func (AssetTask) TableName() string { return "asset_tasks" }

type ScanTaskLog struct {
	ID        uint      `json:"id" gorm:"primaryKey;autoIncrement"`
	TaskID    uint      `json:"task_id" gorm:"index:idx_stl_task"`
	Line      string    `json:"line" gorm:"type:text"`
	CreatedAt time.Time `json:"created_at" gorm:"autoCreateTime;index:idx_stl_time"`
}

func (ScanTaskLog) TableName() string { return "scan_task_logs" }

type VulnTask struct {
	ID        uint      `json:"id" gorm:"primaryKey;autoIncrement"`
	VulnID    int64     `json:"vuln_id" gorm:"index:idx_vt_vuln"`
	TaskID    uint      `json:"task_id" gorm:"index:idx_vt_task"`
	ProjectID *uint     `json:"project_id" gorm:"index:idx_vt_project"`
	FirstSeen time.Time `json:"first_seen" gorm:"autoCreateTime"`
}

func (VulnTask) TableName() string { return "vuln_tasks" }

func EnsureNodeTables(db *gorm.DB) error {
	return db.AutoMigrate(&ScannerNode{}, &ScanTask{}, &SystemSetting{}, &Project{}, &AssetTask{}, &VulnTask{}, &ScanTaskLog{}, &AssetWebResult{}, &AssetChange{})
}

type TaskParams struct {
	Ports      string            `json:"ports,omitempty"`
	Threads    int               `json:"threads,omitempty"`
	Brute      bool              `json:"brute,omitempty"`
	POC        bool              `json:"poc,omitempty"`
	Tags       []string          `json:"tags,omitempty"`
	Screenshot bool              `json:"screenshot,omitempty"`
	DirScan    bool              `json:"dir_scan,omitempty"`
	Crawl      bool              `json:"crawl,omitempty"`
	TimeoutSec int               `json:"timeout_sec,omitempty"`
	Engine     string            `json:"engine,omitempty"`
	Engines    []string          `json:"engines,omitempty"`
	FscanOpts  map[string]string `json:"fscan_opts,omitempty"`

	// Subdomain brute force runs before the engines and feeds the found hosts
	// into the same task.
	SubdomainBrute   bool     `json:"subdomain_brute,omitempty"`
	SubdomainMax     int      `json:"subdomain_max,omitempty"`
	SubdomainThreads int      `json:"subdomain_threads,omitempty"`
	SubdomainWords   []string `json:"subdomain_words,omitempty"`

	// Fingerprint rules and Nuclei templates are resolved from the platform
	// libraries at creation time and carried to the node in the payload.
	FingerprintRules []fingerprint.Wire `json:"fingerprint_rules,omitempty"`
	NucleiTemplates  []nuclei.Wire      `json:"nuclei_templates,omitempty"`
}
