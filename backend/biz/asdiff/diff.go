package asdiff

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"gorm.io/gorm"
)

// Snapshot is one asset as it appeared in a scan.
type Snapshot struct {
	AssetID int64  `json:"asset_id"`
	IP      string `json:"ip"`
	Domain  string `json:"domain"`
	Port    int    `json:"port"`
	Service string `json:"service"`
	Title   string `json:"title"`
	Hash    string `json:"hash"`
	Key     string `json:"key"`
}

// PortChange records a service or title change on an existing host:port.
type PortChange struct {
	Key      string   `json:"key"`
	AssetID  int64    `json:"asset_id"`
	IP       string   `json:"ip"`
	Domain   string   `json:"domain"`
	Port     int      `json:"port"`
	From     Snapshot `json:"from"`
	To       Snapshot `json:"to"`
	Fields   []string `json:"fields"`
}

// Result is the comparison of two scans.
type Result struct {
	FromTask  TaskMeta     `json:"from_task"`
	ToTask    TaskMeta     `json:"to_task"`
	Added     []Snapshot   `json:"added"`
	Removed   []Snapshot   `json:"removed"`
	Changed   []PortChange `json:"changed"`
	Unchanged int          `json:"unchanged"`
	Summary   Summary      `json:"summary"`
}

// Summary is a compact count of the diff.
type Summary struct {
	Added     int `json:"added"`
	Removed   int `json:"removed"`
	Changed   int `json:"changed"`
	Unchanged int `json:"unchanged"`
}

// TaskMeta is the identifying information of a compared task.
type TaskMeta struct {
	ID        uint       `json:"id"`
	Name      string     `json:"name"`
	ProjectID *uint      `json:"project_id,omitempty"`
	Status    string     `json:"status"`
	Finished  *time.Time `json:"finished_at,omitempty"`
	Created   time.Time  `json:"created_at"`
	Targets   string     `json:"targets,omitempty"`
	AssetN    int        `json:"asset_count"`
}

type assetCtx struct {
	Port    any    `json:"port"`
	Title   string `json:"title"`
	Service string `json:"service"`
}

func parseCtx(s string) assetCtx {
	var c assetCtx
	if s != "" {
		_ = json.Unmarshal([]byte(s), &c)
	}
	return c
}

func (c assetCtx) port() int {
	switch v := c.Port.(type) {
	case float64:
		return int(v)
	case json.Number:
		n, _ := v.Int64()
		return int(n)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(v))
		return n
	}
	return 0
}

func snapOf(a model.Asset) Snapshot {
	c := parseCtx(a.Context)
	port := c.port()
	key := strings.ToLower(strings.TrimSpace(a.IP))
	if key == "" {
		key = strings.ToLower(strings.TrimSpace(a.Domain))
	}
	if port > 0 {
		key += ":" + strconv.Itoa(port)
	} else if a.Hash != "" {
		key += "#" + a.Hash
	}
	return Snapshot{
		AssetID: a.ID,
		IP:      a.IP,
		Domain:  a.Domain,
		Port:    port,
		Service: c.Service,
		Title:   c.Title,
		Hash:    a.Hash,
		Key:     key,
	}
}

func loadTaskAssets(db *gorm.DB, taskID uint) (TaskMeta, []Snapshot, error) {
	var t node.ScanTask
	if err := db.First(&t, taskID).Error; err != nil {
		return TaskMeta{}, nil, err
	}
	var assets []model.Asset
	if err := db.Table("assets").Distinct().
		Joins("JOIN asset_tasks ON asset_tasks.asset_id = assets.id").
		Where("asset_tasks.task_id = ?", taskID).
		Order("assets.id").Find(&assets).Error; err != nil {
		return TaskMeta{}, nil, err
	}
	snaps := make([]Snapshot, 0, len(assets))
	for i := range assets {
		snaps = append(snaps, snapOf(assets[i]))
	}
	meta := TaskMeta{
		ID: t.ID, Name: t.Name, ProjectID: t.ProjectID, Status: t.Status,
		Finished: t.FinishedAt, Created: t.CreatedAt, Targets: t.Targets, AssetN: len(snaps),
	}
	return meta, snaps, nil
}

// CompareTasks diffs the assets collected by two scan tasks.
func CompareTasks(db *gorm.DB, fromID, toID uint) (*Result, error) {
	if fromID == 0 || toID == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	fromMeta, from, err := loadTaskAssets(db, fromID)
	if err != nil {
		return nil, err
	}
	toMeta, to, err := loadTaskAssets(db, toID)
	if err != nil {
		return nil, err
	}
	res := CompareSnapshots(from, to)
	res.FromTask = fromMeta
	res.ToTask = toMeta
	return res, nil
}

// CompareSnapshots is the pure comparison used by tests and CompareTasks.
func CompareSnapshots(from, to []Snapshot) *Result {
	fromM := map[string]Snapshot{}
	toM := map[string]Snapshot{}
	for _, s := range from {
		fromM[s.Key] = s
	}
	for _, s := range to {
		toM[s.Key] = s
	}
	res := &Result{Added: []Snapshot{}, Removed: []Snapshot{}, Changed: []PortChange{}}
	for k, s := range toM {
		prev, ok := fromM[k]
		if !ok {
			res.Added = append(res.Added, s)
			continue
		}
		var fields []string
		if prev.Service != s.Service {
			fields = append(fields, "service")
		}
		if prev.Title != s.Title {
			fields = append(fields, "title")
		}
		if prev.Domain != s.Domain && (prev.Domain == "" || s.Domain == "" || prev.Domain != s.Domain) {
			if prev.Domain != s.Domain {
				fields = append(fields, "domain")
			}
		}
		if len(fields) > 0 {
			res.Changed = append(res.Changed, PortChange{
				Key: k, AssetID: s.AssetID, IP: s.IP, Domain: s.Domain, Port: s.Port,
				From: prev, To: s, Fields: fields,
			})
		} else {
			res.Unchanged++
		}
	}
	for k, s := range fromM {
		if _, ok := toM[k]; !ok {
			res.Removed = append(res.Removed, s)
		}
	}
	sort.Slice(res.Added, func(i, j int) bool { return res.Added[i].Key < res.Added[j].Key })
	sort.Slice(res.Removed, func(i, j int) bool { return res.Removed[i].Key < res.Removed[j].Key })
	sort.Slice(res.Changed, func(i, j int) bool { return res.Changed[i].Key < res.Changed[j].Key })
	res.Summary = Summary{Added: len(res.Added), Removed: len(res.Removed), Changed: len(res.Changed), Unchanged: res.Unchanged}
	return res
}

// SuggestPair returns the two most recent finished tasks in a project
// (or for the same target string when projectID is 0 and target is set).
func SuggestPair(db *gorm.DB, projectID uint, targetLike string) (fromID, toID uint, err error) {
	q := db.Model(&node.ScanTask{}).Where("status = ?", "completed")
	if projectID > 0 {
		q = q.Where("project_id = ?", projectID)
	}
	if targetLike != "" {
		q = q.Where("targets LIKE ?", "%"+targetLike+"%")
	}
	var tasks []node.ScanTask
	if err := q.Order("COALESCE(finished_at, created_at) DESC, id DESC").Limit(2).Find(&tasks).Error; err != nil {
		return 0, 0, err
	}
	if len(tasks) < 2 {
		return 0, 0, nil
	}
	// Older first, newer second.
	if tasks[0].ID > tasks[1].ID {
		return tasks[1].ID, tasks[0].ID, nil
	}
	return tasks[0].ID, tasks[1].ID, nil
}
