package v1

import (
	"fmt"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var (
	imageRe    = regexp.MustCompile(`^([a-z0-9.-]+(:[0-9]{1,5})?/)?[a-z0-9]+([._/-][a-z0-9]+)*(:[A-Za-z0-9._-]{1,128})?(@sha256:[a-f0-9]{64})?$`)
	cloudIDRe  = regexp.MustCompile(`^[A-Za-z0-9._-]{0,128}$`)
	portSpecRe = regexp.MustCompile(`^\d{1,5}(-\d{1,5})?(,\d{1,5}(-\d{1,5})?)*$`)
	modelRe    = regexp.MustCompile(`^[A-Za-z0-9._:/@-]{1,128}$`)
)

// ValidateImageRef checks a container image reference (used by cloud-init too).
func ValidateImageRef(v string) bool { return imageRe.MatchString(v) }

// ValidateNATSURL checks a nats:// or tls:// URL without credentials or shell metacharacters.
func ValidateNATSURL(v string) bool {
	if strings.ContainsAny(v, " \t\r\n'\"`$\\;&|<>") {
		return false
	}
	u, err := url.Parse(v)
	if err != nil || u.Host == "" || u.User != nil {
		return false
	}
	return u.Scheme == "nats" || u.Scheme == "tls"
}

// ValidateAIBase allows https endpoints, and plain http only on loopback
// (for a local model server). Credentials in the URL are rejected.
func ValidateAIBase(v string) error {
	u, err := url.Parse(v)
	if err != nil || u.Host == "" || u.User != nil {
		return fmt.Errorf("AI API Base 不是有效的 URL")
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		host := u.Hostname()
		if host == "localhost" {
			return nil
		}
		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
			return nil
		}
		return fmt.Errorf("AI API Base 必须使用 https(仅本机 localhost 允许 http)")
	}
	return fmt.Errorf("AI API Base 必须以 https:// 开头")
}

func validateSetting(k, v string) string {
	if len(v) > 4096 {
		return k + " 过长"
	}
	switch k {
	case "scanner.image":
		if v != "" && !ValidateImageRef(v) {
			return "扫描节点镜像格式不正确,例如 nextassets-scanner:latest 或 registry.example.com/team/scanner:1.0"
		}
	case "platform.public_nats_url":
		if v != "" && !ValidateNATSURL(v) {
			return "NATS 地址格式不正确,例如 nats://203.0.113.10:14222(不要在地址里写账号密码)"
		}
	case "ai.api_base":
		if err := ValidateAIBase(v); err != nil {
			return err.Error()
		}
	case "ai.model":
		if v != "" && !modelRe.MatchString(v) {
			return "模型名称包含非法字符"
		}
	case "scan.retry_max":
		if n, err := strconv.Atoi(v); err != nil || n < 0 || n > 10 {
			return "失败重试次数需在 0-10 之间"
		}
	case "scan.retry_backoff_sec":
		if n, err := strconv.Atoi(v); err != nil || n < 5 || n > 3600 {
			return "重试退避需在 5-3600 秒之间"
		}
	case "notify.dingtalk_webhook", "notify.feishu_webhook", "notify.wecom_webhook", "notify.webhook_url":
		if v != "" {
			if err := node.ValidateWebhookURL(v); err != nil {
				return err.Error()
			}
		}
	case "notify.events":
		for _, e := range strings.Split(v, ",") {
			if _, ok := node.ChangeTypeLabels[strings.TrimSpace(e)]; !ok && strings.TrimSpace(e) != "" {
				return "通知事件只能是 new_port / offline / online / title_change"
			}
		}
	case "ai.enabled", "scan.default_screenshot", "scan.auto_resume", "notify.enabled":
		if v != "true" && v != "false" {
			return k + " 只能是 true 或 false"
		}
	case "cloud.region", "cloud.instance_type", "cloud.image_id", "cloud.vpc_id", "cloud.security_group_id":
		if !cloudIDRe.MatchString(v) {
			return k + " 只能包含字母、数字、点、下划线和短横线"
		}
	case "scan.default_ports":
		if v != "" && !portSpecRe.MatchString(strings.ReplaceAll(v, " ", "")) {
			return "默认端口格式不正确,例如 80,443,8000-9000"
		}
	case "scan.default_threads":
		if n, err := strconv.Atoi(v); err != nil || n < 1 || n > 2000 {
			return "默认并发线程需在 1-2000 之间"
		}
	case "scan.default_timeout":
		if n, err := strconv.Atoi(v); err != nil || n < 0 || n > 7*24*3600 {
			return "默认超时需在 0-604800 秒之间(0 表示不限)"
		}
	}
	return ""
}
