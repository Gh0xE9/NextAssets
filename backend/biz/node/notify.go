package node

// 资产变化通知:钉钉 / 飞书 / 企业微信群机器人与通用 Webhook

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

// NotifyResult 单个渠道的发送结果
type NotifyResult struct {
	Channel string `json:"channel"`
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
}

// NotifyMessage 一条通知
type NotifyMessage struct {
	Title    string
	Markdown string // 钉钉 / 企业微信
	Text     string // 飞书 / 纯文本
	Payload  map[string]any
}

var notifyClient = &http.Client{
	Timeout: 10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// ValidateWebhookURL 只允许 http(s),不允许 URL 内嵌账号密码
func ValidateWebhookURL(v string) error {
	u, err := url.Parse(v)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return fmt.Errorf("The webhook URL must be an http(s) URL without credentials")
	}
	return nil
}

// NotifyChannels 已配置的渠道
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

// SendNotify 发送到指定渠道(channel 为空时发送到全部已配置渠道)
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

// sanitizeURLErr 错误信息里不回显带 token 的完整地址
func sanitizeURLErr(err error, u string) string {
	s := err.Error()
	if pu, e := url.Parse(u); e == nil {
		// 飞书 / 企业微信 / 钉钉的令牌可能在路径或查询串里,只保留协议与主机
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

// 钉钉:加签 sign = urlencode(base64(HmacSHA256(secret, timestamp+"\n"+secret)))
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

// 飞书:签名 sign = base64(HmacSHA256(key=timestamp+"\n"+secret, msg=""))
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

// 企业微信群机器人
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

// 通用 Webhook:JSON 载荷;配置密钥时附带 X-NextAssets-Signature: sha256=hex(HMAC(secret, timestamp + "." + body))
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

// NotifyChanges 推送一个任务产生的资产变化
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

// NotifyLang returns the notification language setting (zh / en)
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

// localizeValue translates stored change values (online / offline / not found) for the message language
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

// BuildChangeMessage builds the change notification in the configured language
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

// TestNotifyMessage 测试消息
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
