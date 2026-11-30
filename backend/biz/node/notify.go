package node

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

type NotifyResult struct {
	Channel string `json:"channel"`
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
}

type NotifyMessage struct {
	Title    string
	Markdown string 
	Text     string 
	Payload  map[string]any
}

var notifyClient = &http.Client{
	Timeout: 10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func ValidateWebhookURL(v string) error {
	u, err := url.Parse(v)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return fmt.Errorf("The webhook URL must be an http(s) URL without credentials")
	}
	return nil
}

func NotifyChannels(db *gorm.DB) []string {
	s := GetSettings(db)
	var out []string
	for _, ch := range []string{"dingtalk", "feishu", "wecom", "webhook"} {
		if notifyURL(s, ch) != "" {
			out = append(out, ch)
		}
	}
	return out
}

func notifyURL(s map[string]string, ch string) string {
	switch ch {
	case "dingtalk":
		return s["notify.dingtalk_webhook"]
	case "feishu":
		return s["notify.feishu_webhook"]
	case "wecom":
		return s["notify.wecom_webhook"]
	case "webhook":
		return s["notify.webhook_url"]
	}
	return ""
}

func SendNotify(db *gorm.DB, channel string, msg NotifyMessage) []NotifyResult {
	s := GetSettings(db)
	chans := NotifyChannels(db)
	if channel != "" {
		chans = []string{channel}
	}
	out := make([]NotifyResult, 0, len(chans))
	for _, ch := range chans {
		u := notifyURL(s, ch)
		r := NotifyResult{Channel: ch}
		if u == "" {
			r.Error = "not configured"
		} else if err := ValidateWebhookURL(u); err != nil {
			r.Error = err.Error()
		} else {
			var err error
			switch ch {
			case "dingtalk":
				err = sendDingTalk(u, s["notify.dingtalk_secret"], msg)
			case "feishu":
				err = sendFeishu(u, s["notify.feishu_secret"], msg)
			case "wecom":
				err = sendWeCom(u, msg)
			case "webhook":
				err = sendWebhook(u, s["notify.webhook_secret"], msg)
			default:
				err = fmt.Errorf("Unknown channel")
			}
			if err != nil {
				r.Error = err.Error()
			} else {
				r.OK = true
			}
		}
		out = append(out, r)
	}
	return out
}

func postJSON(u string, body any, headers map[string]string) ([]byte, error) {
	b, _ := json.Marshal(body)
	req, err := http.NewRequest(http.MethodPost, u, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("User-Agent", "NextAssets-Notify/1.0")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := notifyClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %v", sanitizeURLErr(err, u))
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return rb, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return rb, nil
}

func sanitizeURLErr(err error, u string) string {
	s := err.Error()
	if pu, e := url.Parse(u); e == nil {
		
		s = strings.ReplaceAll(s, u, pu.Scheme+"://"+pu.Host+"/***")
		if pu.RawQuery != "" {
			s = strings.ReplaceAll(s, "?"+pu.RawQuery, "")
		}
		if pu.Path != "" && pu.Path != "/" {
			s = strings.ReplaceAll(s, pu.Scheme+"://"+pu.Host+pu.Path, pu.Scheme+"://"+pu.Host+"/***")
		}
	}
	return s
}

func sendDingTalk(u, secret string, msg NotifyMessage) error {
	if secret != "" {
		ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
		m := hmac.New(sha256.New, []byte(secret))
		m.Write([]byte(ts + "\n" + secret))
		sign := url.QueryEscape(base64.StdEncoding.EncodeToString(m.Sum(nil)))
		sep := "?"
		if strings.Contains(u, "?") {
			sep = "&"
		}
		u += sep + "timestamp=" + ts + "&sign=" + sign
	}
	rb, err := postJSON(u, map[string]any{
		"msgtype":  "markdown",
		"markdown": map[string]string{"title": msg.Title, "text": msg.Markdown},
	}, nil)
	if err != nil {
		return err
	}
	return checkErrcode(rb, "errcode", "errmsg")
}

func sendFeishu(u, secret string, msg NotifyMessage) error {
	body := map[string]any{
		"msg_type": "text",
		"content":  map[string]string{"text": msg.Title + "\n" + msg.Text},
	}
	if secret != "" {
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		m := hmac.New(sha256.New, []byte(ts+"\n"+secret))
		body["timestamp"] = ts
		body["sign"] = base64.StdEncoding.EncodeToString(m.Sum(nil))
	}
	rb, err := postJSON(u, body, nil)
	if err != nil {
		return err
	}
	var r struct {
		Code       *int   `json:"code"`
		Msg        string `json:"msg"`
		StatusCode *int   `json:"StatusCode"`
	}
	_ = json.Unmarshal(rb, &r)
	if r.Code != nil && *r.Code != 0 {
		return fmt.Errorf("Feishu returned %d: %s", *r.Code, r.Msg)
	}
	if r.StatusCode != nil && *r.StatusCode != 0 {
		return fmt.Errorf("Feishu returned StatusCode %d", *r.StatusCode)
	}
	return nil
}

func sendWeCom(u string, msg NotifyMessage) error {
	rb, err := postJSON(u, map[string]any{
		"msgtype":  "markdown",
		"markdown": map[string]string{"content": msg.Markdown},
	}, nil)
	if err != nil {
		return err
	}
	return checkErrcode(rb, "errcode", "errmsg")
}

func sendWebhook(u, secret string, msg NotifyMessage) error {
	payload := map[string]any{"title": msg.Title, "text": msg.Text}
	for k, v := range msg.Payload {
		payload[k] = v
	}
	b, _ := json.Marshal(payload)
	headers := map[string]string{}
	if secret != "" {
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		m := hmac.New(sha256.New, []byte(secret))
		m.Write([]byte(ts + "." + string(b)))
		headers["X-NextAssets-Timestamp"] = ts
		headers["X-NextAssets-Signature"] = "sha256=" + hex.EncodeToString(m.Sum(nil))
	}
	_, err := postJSON(u, json.RawMessage(b), headers)
	return err
}

func checkErrcode(rb []byte, codeKey, msgKey string) error {
	var r map[string]any
	if json.Unmarshal(rb, &r) != nil {
		return nil
	}
	if c, ok := r[codeKey].(float64); ok && c != 0 {
		return fmt.Errorf("returned %s=%v: %v", codeKey, c, r[msgKey])
	}
	return nil
}

func NotifyChanges(db *gorm.DB, t *ScanTask, changes []AssetChange) []NotifyResult {
	if GetSetting(db, "notify.enabled") != "true" || len(NotifyChannels(db)) == 0 {
		return nil
	}
	allowed := map[string]bool{}
	for _, e := range strings.Split(GetSetting(db, "notify.events"), ",") {
		allowed[strings.TrimSpace(e)] = true
	}
	var picked []AssetChange
	for _, c := range changes {
		if allowed[c.ChangeType] {
			picked = append(picked, c)
		}
	}
	if len(picked) == 0 {
		return nil
	}
	return SendNotify(db, "", BuildChangeMessage(db, t, picked))
}

func NotifyLang(db *gorm.DB) string {
	if GetSetting(db, "notify.lang") == "en" {
		return "en"
	}
	return "zh"
}

var notifyText = map[string]map[string]string{
	"zh": {"no_project": "未归属项目", "title": "NextAssets 资产变化 · %s", "md_head": "### %s\n\n- 任务:#%d %s\n- 变化:%s\n- 时间:%s\n\n",
		"txt_head": "任务:#%d %s\n变化:%s\n", "more_md": "\n… 共 %d 条,请在平台查看\n", "more_txt": "… 共 %d 条,请在平台查看\n",
		"test_title": "NextAssets 通知测试", "test_body": "这是一条测试消息,收到说明机器人配置正确。", "time": "时间",
		"offline_detail": "本次复扫未发现"},
	"en": {"no_project": "No project", "title": "NextAssets asset changes · %s", "md_head": "### %s\n\n- Task: #%d %s\n- Changes: %s\n- Time: %s\n\n",
		"txt_head": "Task: #%d %s\nChanges: %s\n", "more_md": "\n… %d changes in total; see the platform for details\n", "more_txt": "… %d changes in total; see the platform for details\n",
		"test_title": "NextAssets notification test", "test_body": "This is a test message. If you received it, the bot is configured correctly.", "time": "Time",
		"offline_detail": "not found in this rescan"},
}

func localizeValue(lang, v string) string {
	if lang != "zh" {
		switch v {
		case "在线":
			return "online"
		case "离线":
			return "offline"
		case "本次复扫未发现":
			return notifyText["en"]["offline_detail"]
		}
		return v
	}
	switch v {
	case "online":
		return "在线"
	case "offline":
		return "离线"
	case "not found in this rescan":
		return notifyText["zh"]["offline_detail"]
	}
	return v
}

func BuildChangeMessage(db *gorm.DB, t *ScanTask, changes []AssetChange) NotifyMessage {
	lang := NotifyLang(db)
	tx := notifyText[lang]
	project := tx["no_project"]
	if t.ProjectID != nil {
		var p Project
		if db.Select("name").First(&p, *t.ProjectID).Error == nil {
			project = p.Name
		}
	}
	title := fmt.Sprintf(tx["title"], project)
	var md, txt strings.Builder
	fmt.Fprintf(&md, tx["md_head"], title, t.ID, t.Name, summarizeChanges(lang, changes), time.Now().Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&txt, tx["txt_head"], t.ID, t.Name, summarizeChanges(lang, changes))
	items := make([]map[string]any, 0, len(changes))
	for i, c := range changes {
		addr := c.IP
		if c.Port > 0 {
			addr = fmt.Sprintf("%s:%d", c.IP, c.Port)
		}
		detail := localizeValue(lang, c.NewValue)
		if c.ChangeType == "title_change" {
			detail = fmt.Sprintf("%q → %q", c.OldValue, c.NewValue)
		} else if c.ChangeType == "offline" {
			detail = c.OldValue
		}
		label := ChangeLabel(lang, c.ChangeType)
		if i < 20 {
			fmt.Fprintf(&md, "- **%s** %s %s\n", label, addr, detail)
			fmt.Fprintf(&txt, "[%s] %s %s\n", label, addr, detail)
		}
		items = append(items, map[string]any{"type": c.ChangeType, "label": label, "ip": c.IP, "port": c.Port,
			"domain": c.Domain, "old": c.OldValue, "new": c.NewValue, "asset_id": c.AssetID})
	}
	if len(changes) > 20 {
		fmt.Fprintf(&md, tx["more_md"], len(changes))
		fmt.Fprintf(&txt, tx["more_txt"], len(changes))
	}
	return NotifyMessage{Title: title, Markdown: md.String(), Text: txt.String(), Payload: map[string]any{
		"event": "asset_changes", "project": project, "project_id": t.ProjectID, "task_id": t.ID, "task_name": t.Name, "changes": items,
	}}
}

func TestNotifyMessage(lang string) NotifyMessage {
	now := time.Now().Format("2006-01-02 15:04:05")
	tx, ok := notifyText[lang]
	if !ok {
		tx = notifyText["zh"]
	}
	return NotifyMessage{
		Title:    tx["test_title"],
		Markdown: "### " + tx["test_title"] + "\n\n" + tx["test_body"] + "\n\n- " + tx["time"] + ": " + now,
		Text:     tx["test_body"] + "\n" + tx["time"] + ": " + now,
		Payload:  map[string]any{"event": "test", "time": now},
	}
}

// EventNames is the set of notification events the console can subscribe to.
var EventNames = map[string]map[string]string{
	"zh": {
		"new_port": "新增端口", "offline": "资产下线", "online": "资产恢复", "title_change": "标题变化",
		"task_completed": "任务完成", "task_failed": "任务失败", "node_offline": "节点离线",
		"new_vuln": "新发现风险", "cert_expiry": "证书即将过期", "critical_port": "高危端口暴露",
	},
	"en": {
		"new_port": "New port", "offline": "Asset offline", "online": "Asset back online", "title_change": "Title changed",
		"task_completed": "Task completed", "task_failed": "Task failed", "node_offline": "Node offline",
		"new_vuln": "New risk found", "cert_expiry": "Certificate expiring", "critical_port": "Critical port exposed",
	},
}

func EventAllowed(db *gorm.DB, event string) bool {
	if GetSetting(db, "notify.enabled") != "true" || len(NotifyChannels(db)) == 0 {
		return false
	}
	for _, e := range strings.Split(GetSetting(db, "notify.events"), ",") {
		if strings.TrimSpace(e) == event {
			return true
		}
	}
	return false
}

func NotifyEvent(db *gorm.DB, event string, msg NotifyMessage) []NotifyResult {
	if !EventAllowed(db, event) {
		return nil
	}
	if msg.Payload == nil {
		msg.Payload = map[string]any{}
	}
	msg.Payload["event"] = event
	return SendNotify(db, "", msg)
}

func NotifyTaskFinished(db *gorm.DB, t *ScanTask, ok bool) {
	if t == nil {
		return
	}
	event := "task_completed"
	if !ok {
		event = "task_failed"
	}
	lang := NotifyLang(db)
	project := eventProjectName(db, t.ProjectID, lang)
	var title, body string
	if lang == "en" {
		if ok {
			title = fmt.Sprintf("NextAssets task completed · %s", project)
			body = fmt.Sprintf("Task #%d %s finished successfully.", t.ID, t.Name)
		} else {
			title = fmt.Sprintf("NextAssets task failed · %s", project)
			body = fmt.Sprintf("Task #%d %s failed.", t.ID, t.Name)
			if t.Error != "" {
				body += " " + sanitizeNotifyText(t.Error)
			}
		}
	} else {
		if ok {
			title = fmt.Sprintf("NextAssets 任务完成 · %s", project)
			body = fmt.Sprintf("任务 #%d %s 已成功完成。", t.ID, t.Name)
		} else {
			title = fmt.Sprintf("NextAssets 任务失败 · %s", project)
			body = fmt.Sprintf("任务 #%d %s 执行失败。", t.ID, t.Name)
			if t.Error != "" {
				body += " " + sanitizeNotifyText(t.Error)
			}
		}
	}
	NotifyEvent(db, event, NotifyMessage{
		Title: title, Markdown: "### " + title + "\n\n" + body, Text: body,
		Payload: map[string]any{"task_id": t.ID, "task_name": t.Name, "project_id": t.ProjectID, "ok": ok},
	})
}

func NotifyNodeOffline(db *gorm.DB, ids []uint) {
	if len(ids) == 0 {
		return
	}
	var nodes []ScannerNode
	if err := db.Where("id IN ?", ids).Find(&nodes).Error; err != nil || len(nodes) == 0 {
		return
	}
	lang := NotifyLang(db)
	var names []string
	for _, n := range nodes {
		label := n.Name
		if label == "" {
			label = fmt.Sprintf("#%d", n.ID)
		}
		names = append(names, label)
	}
	var title, body string
	if lang == "en" {
		title = "NextAssets node offline"
		body = fmt.Sprintf("%d scanner node(s) went offline: %s. Unfinished work will be requeued when the node is marked lost.", len(nodes), strings.Join(names, ", "))
	} else {
		title = "NextAssets 节点离线"
		body = fmt.Sprintf("%d 个扫描节点已离线: %s。节点被标记丢失后，未完成的工作会重新排队。", len(nodes), strings.Join(names, ", "))
	}
	NotifyEvent(db, "node_offline", NotifyMessage{
		Title: title, Markdown: "### " + title + "\n\n" + body, Text: body,
		Payload: map[string]any{"node_ids": ids, "names": names},
	})
}

func NotifyNewVuln(db *gorm.DB, taskID uint, name, risk string, assetIDs []int64) {
	lang := NotifyLang(db)
	var t ScanTask
	_ = db.First(&t, taskID).Error
	project := eventProjectName(db, t.ProjectID, lang)
	risk = sanitizeNotifyText(risk)
	name = sanitizeNotifyText(name)
	var title, body string
	if lang == "en" {
		title = fmt.Sprintf("NextAssets new risk · %s", project)
		body = fmt.Sprintf("A %s finding was reported: %s (task #%d).", risk, name, taskID)
	} else {
		title = fmt.Sprintf("NextAssets 新发现风险 · %s", project)
		body = fmt.Sprintf("任务 #%d 报告了一条 %s 风险: %s。", taskID, risk, name)
	}
	NotifyEvent(db, "new_vuln", NotifyMessage{
		Title: title, Markdown: "### " + title + "\n\n" + body, Text: body,
		Payload: map[string]any{"task_id": taskID, "name": name, "risk": risk, "asset_ids": assetIDs},
	})
}

func NotifyWatchAlerts(db *gorm.DB, kind string, findings int, preview string) {
	event := "cert_expiry"
	if kind == "port" {
		event = "critical_port"
	}
	lang := NotifyLang(db)
	var title, body string
	if lang == "en" {
		if kind == "port" {
			title = "NextAssets critical port exposure"
			body = fmt.Sprintf("%d watched port(s) are exposed on known assets.", findings)
		} else {
			title = "NextAssets certificate expiry"
			body = fmt.Sprintf("%d certificate(s) are expiring or have expired.", findings)
		}
	} else {
		if kind == "port" {
			title = "NextAssets 高危端口暴露"
			body = fmt.Sprintf("已知资产上发现 %d 个被监视的开放端口。", findings)
		} else {
			title = "NextAssets 证书即将过期"
			body = fmt.Sprintf("有 %d 张证书即将过期或已经过期。", findings)
		}
	}
	if preview != "" {
		body += "\n" + sanitizeNotifyText(preview)
	}
	NotifyEvent(db, event, NotifyMessage{
		Title: title, Markdown: "### " + title + "\n\n" + body, Text: body,
		Payload: map[string]any{"kind": kind, "count": findings},
	})
}

func eventProjectName(db *gorm.DB, id *uint, lang string) string {
	if id == nil {
		if lang == "en" {
			return "No project"
		}
		return "未归属项目"
	}
	var p Project
	if db.Select("name").First(&p, *id).Error == nil && p.Name != "" {
		return p.Name
	}
	return fmt.Sprintf("#%d", *id)
}

// sanitizeNotifyText strips secrets and overly long payloads from notification bodies.
func sanitizeNotifyText(s string) string {
	s = strings.TrimSpace(s)
	lower := strings.ToLower(s)
	for _, needle := range []string{"password", "passwd", "secret", "token", "access_key", "api_key", "authorization"} {
		if strings.Contains(lower, needle) {
			// Keep the heading, drop anything that looks like a secret assignment.
			return "[details omitted]"
		}
	}
	if len(s) > 240 {
		s = s[:240] + "…"
	}
	return s
}
