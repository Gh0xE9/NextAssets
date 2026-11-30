// Package report 按项目或任务汇总扫描结果,导出 Excel(xlsx)与 PDF 报告。
// 报告只包含资产、漏洞名称/等级/描述与变化记录,不包含请求/响应原文。
package report

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"gorm.io/gorm"
)

// KV 键值行
type KV struct{ K, V string }

// Table 一张表
type Table struct {
	Title   string
	Headers []string
	Widths  []float64 // 相对列宽
	Rows    [][]string
}

// Report 报告内容(xlsx 与 PDF 共用)
type Report struct {
	Lang        string // "zh" or "en"
	Title       string
	Subtitle    string
	FileBase    string
	GeneratedAt time.Time
	Meta        []KV
	Stats       []KV
	Tables      []Table
}

const maxRows = 20000

func fmtTime(t *time.Time) string {
	if t == nil || t.IsZero() {
		return "-"
	}
	return t.In(time.Local).Format("2006-01-02 15:04:05")
}

func clip(s string, n int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r", ""))
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

type assetCtx struct {
	Port       any    `json:"port"`
	Title      string `json:"title"`
	Service    string `json:"service"`
	URL        string `json:"url"`
	Finger     any    `json:"finger"`
	StatusCode any    `json:"status_code"`
	Server     string `json:"server"`
}

func anyStr(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case []any:
		parts := make([]string, 0, len(x))
		for _, e := range x {
			if s := anyStr(e); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, ", ")
	default:
		b, _ := json.Marshal(x)
		return string(b)
	}
}

var statusLabel = map[string]string{
	"pending": "待执行", "dispatched": "已下发", "running": "运行中", "paused": "已暂停", "interrupted": "已中断",
	"retry_wait": "等待重试", "completed": "已完成", "failed": "失败", "cancelled": "已取消",
}

var vulnStatus = map[int8]string{0: "已验证", 1: "验证中", 2: "验证失败"}

// riskLabel shows a stored risk level in the report language
func riskLabel(lang, r string) string {
	if lang != "en" {
		return r
	}
	switch riskOrder(r) {
	case 0:
		return "Critical"
	case 1:
		return "High"
	case 2:
		return "Medium"
	case 3:
		return "Low"
	}
	if r == "未知" {
		return "Unknown"
	}
	return r
}

func riskOrder(r string) int {
	switch strings.ToLower(r) {
	case "critical", "严重", "危急":
		return 0
	case "high", "高危", "高":
		return 1
	case "medium", "中危", "中":
		return 2
	case "low", "低危", "低":
		return 3
	}
	return 4
}

func assetTable(lang string, db *gorm.DB, where string, arg any) (Table, map[string]int, int, int) {
	var assets []model.Asset
	db.Table("assets").Distinct().Joins("JOIN asset_tasks ON asset_tasks.asset_id = assets.id").
		Where(where, arg).Order("assets.ip, assets.id").Limit(maxRows).Find(&assets)
	ids := make([]int64, 0, len(assets))
	for _, a := range assets {
		ids = append(ids, a.ID)
	}
	first := map[int64]time.Time{}
	if len(ids) > 0 {
		var rows []struct {
			AssetID   int64
			FirstSeen time.Time
		}
		db.Table("asset_tasks").Select("asset_id, MIN(first_seen) AS first_seen").Where("asset_id IN ?", ids).Group("asset_id").Scan(&rows)
		for _, r := range rows {
			first[r.AssetID] = r.FirstSeen
		}
	}
	services := map[string]int{}
	ips := map[string]bool{}
	online := 0
	t := Table{Title: tr(lang, "资产清单"), Headers: []string{"IP", tr(lang, "端口"), tr(lang, "域名"), tr(lang, "服务"), tr(lang, "标题"), "URL", tr(lang, "指纹"), tr(lang, "状态"), tr(lang, "首次发现"), tr(lang, "最近更新")},
		Widths: []float64{1.0, 0.45, 1.1, 0.6, 1.6, 1.6, 1.3, 0.45, 1.25, 1.25}}
	for _, a := range assets {
		var c assetCtx
		_ = json.Unmarshal([]byte(a.Context), &c)
		st := tr(lang, "在线")
		if a.Status == 0 {
			st = tr(lang, "离线")
		} else {
			online++
		}
		if c.Service != "" {
			services[c.Service]++
		}
		ips[a.IP] = true
		fs := first[a.ID]
		ut := a.UpdateTime
		t.Rows = append(t.Rows, []string{a.IP, anyStr(c.Port), a.Domain, c.Service, clip(c.Title, 80), clip(c.URL, 120), clip(anyStr(c.Finger), 120), st, fmtTime(&fs), fmtTime(&ut)})
	}
	return t, services, len(ips), online
}

func vulnTable(lang string, db *gorm.DB, where string, arg any) (Table, map[string]int) {
	var vulns []model.Vuln
	db.Table("vuln").Distinct().Joins("JOIN vuln_tasks ON vuln_tasks.vuln_id = vuln.id").
		Where(where, arg).Order("vuln.id").Limit(maxRows).Find(&vulns)
	sort.SliceStable(vulns, func(i, j int) bool { return riskOrder(vulns[i].Risk) < riskOrder(vulns[j].Risk) })
	risks := map[string]int{}
	t := Table{Title: tr(lang, "漏洞清单"), Headers: []string{tr(lang, "等级"), tr(lang, "名称"), tr(lang, "状态"), tr(lang, "描述")}, Widths: []float64{0.6, 2.4, 0.7, 5}}
	for _, v := range vulns {
		r := v.Risk
		if r == "" {
			r = tr(lang, "未知")
		}
		r = riskLabel(lang, r)
		risks[r]++
		t.Rows = append(t.Rows, []string{r, clip(v.Name, 200), tr(lang, vulnStatus[v.Status]), clip(v.Description, 300)})
	}
	return t, risks
}

func countsText(m map[string]int, limit int) string {
	type kv struct {
		k string
		n int
	}
	var l []kv
	for k, n := range m {
		l = append(l, kv{k, n})
	}
	sort.Slice(l, func(i, j int) bool { return l[i].n > l[j].n || (l[i].n == l[j].n && l[i].k < l[j].k) })
	var parts []string
	for i, x := range l {
		if i >= limit {
			break
		}
		parts = append(parts, fmt.Sprintf("%s %d", x.k, x.n))
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, ", ")
}

func taskTargets(lang string, t *node.ScanTask) string {
	var l []string
	_ = json.Unmarshal([]byte(t.Targets), &l)
	if len(l) > 20 {
		return strings.Join(l[:20], ", ") + fmt.Sprintf(tr(lang, " 等 %d 个"), len(l))
	}
	return strings.Join(l, ", ")
}

func nodeName(lang string, db *gorm.DB, id *uint) string {
	if id == nil {
		return tr(lang, "自动分配")
	}
	var n node.ScannerNode
	if db.Select("name").First(&n, *id).Error == nil {
		return n.Name
	}
	return fmt.Sprintf("#%d", *id)
}

func safeName(s string) string {
	r := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_", " ", "_")
	return clip(r.Replace(s), 60)
}

// ProjectReport 项目报告
func ProjectReport(db *gorm.DB, projectID uint, lang string) (*Report, error) {
	var p node.Project
	if err := db.First(&p, projectID).Error; err != nil {
		return nil, errors.New(tr(lang, "项目不存在"))
	}
	now := time.Now()
	at, services, ipCount, online := assetTable(lang, db, "asset_tasks.project_id = ?", projectID)
	vt, risks := vulnTable(lang, db, "vuln_tasks.project_id = ?", projectID)

	var tasks []node.ScanTask
	db.Where("project_id = ?", projectID).Order("id DESC").Limit(maxRows).Find(&tasks)
	tt := Table{Title: tr(lang, "扫描任务"), Headers: []string{"ID", tr(lang, "名称"), tr(lang, "来源"), tr(lang, "引擎"), tr(lang, "状态"), tr(lang, "节点"), tr(lang, "目标"), tr(lang, "创建时间"), tr(lang, "完成时间"), tr(lang, "结果")},
		Widths: []float64{0.35, 1.8, 0.65, 0.8, 0.6, 1, 1.6, 1.25, 1.25, 2}}
	statusCount := map[string]int{}
	srcLabel := map[string]string{"manual": tr(lang, "手动"), "monitor": tr(lang, "定时复扫"), "rescan": tr(lang, "重新扫描")}
	for i := range tasks {
		t := &tasks[i]
		statusCount[tr(lang, statusLabel[t.Status])]++
		src := srcLabel[t.Source]
		if src == "" {
			src = t.Source
		}
		ct := t.CreatedAt
		tt.Rows = append(tt.Rows, []string{strconv.Itoa(int(t.ID)), clip(t.Name, 80), src, t.Engine, tr(lang, statusLabel[t.Status]), nodeName(lang, db, t.NodeID),
			clip(taskTargets(lang, t), 200), fmtTime(&ct), fmtTime(t.FinishedAt), clip(t.ResultSummary, 160)})
	}

	var changes []node.AssetChange
	db.Where("project_id = ?", projectID).Order("id DESC").Limit(maxRows).Find(&changes)
	ch := Table{Title: tr(lang, "资产变化记录"), Headers: []string{tr(lang, "时间"), tr(lang, "类型"), tr(lang, "资产"), tr(lang, "原值"), tr(lang, "新值"), tr(lang, "任务")}, Widths: []float64{1.25, 0.7, 1.3, 2.2, 2.2, 0.5}}
	chCount := map[string]int{}
	for _, c := range changes {
		addr := c.IP
		if c.Port > 0 {
			addr = fmt.Sprintf("%s:%d", c.IP, c.Port)
		}
		label := node.ChangeLabel(lang, c.ChangeType)
		chCount[label]++
		ct := c.CreatedAt
		ch.Rows = append(ch.Rows, []string{fmtTime(&ct), label, addr, clip(c.OldValue, 120), clip(c.NewValue, 120), "#" + strconv.Itoa(int(c.TaskID))})
	}

	monitor := tr(lang, "未开启")
	if p.MonitorEnabled {
		monitor = fmt.Sprintf(tr(lang, "每 %d 分钟,端口 %s,下次 %s"), p.MonitorIntervalMin, p.MonitorPorts, fmtTime(p.MonitorNextRun))
	}
	ct := p.CreatedAt
	r := &Report{
		Lang:        lang,
		Title:       tr(lang, "项目扫描报告 · ") + p.Name,
		Subtitle:    clip(p.Description, 200),
		FileBase:    fmt.Sprintf(tr(lang, "NextAssets_项目_%s_%s"), safeName(p.Name), now.Format("20060102_1504")),
		GeneratedAt: now,
		Meta: []KV{{tr(lang, "项目"), p.Name}, {tr(lang, "项目 ID"), strconv.Itoa(int(p.ID))}, {tr(lang, "创建时间"), fmtTime(&ct)}, {tr(lang, "定时复扫"), monitor},
			{tr(lang, "生成时间"), now.Format("2006-01-02 15:04:05 MST")}},
		Stats: []KV{{tr(lang, "任务"), fmt.Sprintf("%d(%s)", len(tasks), countsText(statusCount, 6))},
			{tr(lang, "资产"), fmt.Sprintf(tr(lang, "%d(在线 %d,离线 %d)"), len(at.Rows), online, len(at.Rows)-online)},
			{"IP", strconv.Itoa(ipCount)}, {tr(lang, "服务分布"), countsText(services, 8)},
			{tr(lang, "漏洞"), fmt.Sprintf("%d(%s)", len(vt.Rows), countsText(risks, 5))},
			{tr(lang, "资产变化"), fmt.Sprintf("%d(%s)", len(ch.Rows), countsText(chCount, 4))}},
		Tables: []Table{at, vt, ch, tt},
	}
	return r, nil
}

// TaskReport 任务报告
func TaskReport(db *gorm.DB, taskID uint, lang string) (*Report, error) {
	var t node.ScanTask
	if err := db.First(&t, taskID).Error; err != nil {
		return nil, errors.New(tr(lang, "任务不存在"))
	}
	now := time.Now()
	at, services, ipCount, online := assetTable(lang, db, "asset_tasks.task_id = ?", taskID)
	vt, risks := vulnTable(lang, db, "vuln_tasks.task_id = ?", taskID)
	project := "-"
	if t.ProjectID != nil {
		var p node.Project
		if db.Select("name").First(&p, *t.ProjectID).Error == nil {
			project = p.Name
		}
	}
	var params map[string]any
	_ = json.Unmarshal([]byte(t.Params), &params)
	ports := anyStr(params["ports"])
	if ports == "" {
		ports = tr(lang, "默认")
	}
	dur := "-"
	if t.StartedAt != nil && t.FinishedAt != nil {
		dur = t.FinishedAt.Sub(*t.StartedAt).Round(time.Second).String()
	}
	var changes []node.AssetChange
	db.Where("task_id = ?", taskID).Order("id").Limit(maxRows).Find(&changes)
	ch := Table{Title: tr(lang, "本次发现的资产变化"), Headers: []string{tr(lang, "时间"), tr(lang, "类型"), tr(lang, "资产"), tr(lang, "原值"), tr(lang, "新值")}, Widths: []float64{1.25, 0.7, 1.3, 2.4, 2.4}}
	for _, c := range changes {
		addr := c.IP
		if c.Port > 0 {
			addr = fmt.Sprintf("%s:%d", c.IP, c.Port)
		}
		ct := c.CreatedAt
		ch.Rows = append(ch.Rows, []string{fmtTime(&ct), node.ChangeLabel(lang, c.ChangeType), addr, clip(c.OldValue, 120), clip(c.NewValue, 120)})
	}
	ct := t.CreatedAt
	tables := []Table{at, vt}
	if len(ch.Rows) > 0 {
		tables = append(tables, ch)
	}
	return &Report{
		Lang:        lang,
		Title:       fmt.Sprintf(tr(lang, "任务扫描报告 · #%d %s"), t.ID, t.Name),
		Subtitle:    tr(lang, "所属项目:") + project,
		FileBase:    fmt.Sprintf(tr(lang, "NextAssets_任务%d_%s"), t.ID, now.Format("20060102_1504")),
		GeneratedAt: now,
		Meta: []KV{{tr(lang, "任务"), fmt.Sprintf("#%d %s", t.ID, t.Name)}, {tr(lang, "所属项目"), project}, {tr(lang, "状态"), tr(lang, statusLabel[t.Status])},
			{tr(lang, "引擎"), t.Engine}, {tr(lang, "节点"), nodeName(lang, db, t.NodeID)}, {tr(lang, "目标"), taskTargets(lang, &t)}, {tr(lang, "端口"), ports},
			{tr(lang, "执行次数"), strconv.Itoa(t.Attempt)}, {tr(lang, "创建时间"), fmtTime(&ct)}, {tr(lang, "开始时间"), fmtTime(t.StartedAt)},
			{tr(lang, "完成时间"), fmtTime(t.FinishedAt)}, {tr(lang, "耗时"), dur}, {tr(lang, "结果摘要"), clip(t.ResultSummary, 300)},
			{tr(lang, "生成时间"), now.Format("2006-01-02 15:04:05 MST")}},
		Stats: []KV{{tr(lang, "资产"), fmt.Sprintf(tr(lang, "%d(在线 %d)"), len(at.Rows), online)}, {"IP", strconv.Itoa(ipCount)},
			{tr(lang, "服务分布"), countsText(services, 8)}, {tr(lang, "漏洞"), fmt.Sprintf("%d(%s)", len(vt.Rows), countsText(risks, 5))},
			{tr(lang, "资产变化"), strconv.Itoa(len(ch.Rows))}},
		Tables: tables,
	}, nil
}
