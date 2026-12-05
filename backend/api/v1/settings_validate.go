package v1

import (
	"fmt"
	"github.com/Gh0xE9/NextAssets/backend/biz/cloudaws"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/Gh0xE9/NextAssets/backend/biz/watch"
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
	awsKeyIDRe = regexp.MustCompile(`^[A-Z0-9]{16,128}$`)
	intelKeyRe = regexp.MustCompile(`^[A-Za-z0-9._-]{4,256}$`)
)

func ValidateImageRef(v string) bool { return imageRe.MatchString(v) }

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

func ValidateImageURL(v string) bool {
	if strings.ContainsAny(v, " \t\r\n'\"`$\\;|<>") {
		return false
	}
	u, err := url.Parse(v)
	if err != nil || u.Host == "" || u.User != nil {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https"
}

func ValidateAIBase(v string) error {
	u, err := url.Parse(v)
	if err != nil || u.Host == "" || u.User != nil {
		return fmt.Errorf("The AI API Base is not a valid URL")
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
		return fmt.Errorf("The AI API Base must use https (http is allowed only for localhost)")
	}
	return fmt.Errorf("The AI API Base must start with https://")
}

func validateSetting(k, v string) string {
	if len(v) > 4096 {
		return k + " is too long"
	}
	switch k {
	case "scanner.image":
		if v != "" && !ValidateImageRef(v) {
			return "Invalid scanner image, e.g. nextassets-scanner:latest or registry.example.com/team/scanner:1.0"
		}
	case "scanner.image_url":
		if v != "" && !ValidateImageURL(v) {
			return "Invalid scanner image archive URL, e.g. https://bucket.example.com/nextassets-scanner.tar.gz"
		}
	case "platform.public_nats_url":
		if v != "" && !ValidateNATSURL(v) {
			return "Invalid NATS address, e.g. nats://203.0.113.10:14222 (do not put credentials in the address)"
		}
	case "ai.api_base":
		if v != "" {
			if err := ValidateAIBase(v); err != nil {
				return err.Error()
			}
		}
	case "ai.provider":
		switch v {
		case "", "openai_compatible", "openai", "deepseek", "ollama", "custom":
		default:
			return "Unsupported AI provider"
		}
	case "ai.max_steps":
		if n, err := strconv.Atoi(v); err != nil || n < 1 || n > 30 {
			return "Assistant steps per turn must be between 1 and 30"
		}
	case "ai.model":
		if v != "" && !modelRe.MatchString(v) {
			return "The model name contains invalid characters"
		}
	case "scan.retry_max":
		if n, err := strconv.Atoi(v); err != nil || n < 0 || n > 10 {
			return "The retry count must be between 0 and 10"
		}
	case "scan.retry_backoff_sec":
		if n, err := strconv.Atoi(v); err != nil || n < 5 || n > 3600 {
			return "The retry backoff must be between 5 and 3600 seconds"
		}
	case "notify.dingtalk_webhook", "notify.feishu_webhook", "notify.wecom_webhook", "notify.webhook_url":
		if v != "" {
			if err := node.ValidateWebhookURL(v); err != nil {
				return err.Error()
			}
		}
	case "notify.events":
		for _, e := range strings.Split(v, ",") {
			e = strings.TrimSpace(e)
			if e == "" {
				continue
			}
			if _, ok := node.EventNames["en"][e]; !ok {
				return "Unknown notification event: " + e
			}
		}
	case "watch.enabled":
		if v != "true" && v != "false" {
			return "watch.enabled must be true or false"
		}
	case "watch.interval_min":
		if n, err := strconv.Atoi(v); err != nil || n < 15 || n > 24*60 {
			return "The watch interval must be between 15 and 1440 minutes"
		}
	case "watch.cert_windows":
		if len(watch.ParseWindows(v)) == 0 {
			return "Enter expiry windows in days, e.g. 30,14,7"
		}
	case "watch.critical_ports":
		if len(watch.ParsePortList(v)) == 0 {
			return "Enter at least one critical port, e.g. 22,3389,445"
		}
	case "watch.alert_cooldown_hours":
		if n, err := strconv.Atoi(v); err != nil || n < 1 || n > 30*24 {
			return "The alert cooldown must be between 1 and 720 hours"
		}
	case "notify.lang":
		if v != "zh" && v != "en" {
			return "notify.lang must be zh or en"
		}
	case "aws.regions":
		if _, err := cloudaws.ParseRegions(v); err != nil {
			return err.Error() + " (e.g. us-east-1,ap-northeast-1)"
		}
	case "aws.endpoint":
		if err := cloudaws.ValidateEndpoint(v); err != nil {
			return err.Error()
		}
	case "aws.access_key_id":
		if v != "" && !awsKeyIDRe.MatchString(v) {
			return "Invalid AWS access key ID"
		}
	case "ai.enabled", "scan.default_screenshot", "scan.auto_resume", "notify.enabled", "aws.include_private":
		if v != "true" && v != "false" {
			return k + " must be true or false"
		}
	case "cloud.region", "cloud.instance_type", "cloud.image_id", "cloud.vpc_id", "cloud.security_group_id":
		if !cloudIDRe.MatchString(v) {
			return k + " may only contain letters, digits, dots, underscores and hyphens"
		}
	case "scan.default_ports":
		if v != "" && !portSpecRe.MatchString(strings.ReplaceAll(v, " ", "")) {
			return "Invalid default ports, e.g. 80,443,8000-9000"
		}
	case "scan.default_threads":
		if n, err := strconv.Atoi(v); err != nil || n < 1 || n > 2000 {
			return "Default concurrency must be between 1 and 2000"
		}
	case "scan.default_timeout":
		if n, err := strconv.Atoi(v); err != nil || n < 0 || n > 7*24*3600 {
			return "Default timeout must be between 0 and 604800 seconds (0 = unlimited)"
		}
	case "intel.provider":
		if v != "" && v != "qichacha" && v != "tianyancha" {
			return "Unsupported enterprise intel provider"
		}
	case "intel.qcc_key", "intel.qcc_secret_key", "intel.tyc_token":
		if v != "" && !intelKeyRe.MatchString(v) {
			return k + " may only contain letters, digits, dots, underscores and hyphens"
		}
	}
	return ""
}
