package fscanopts

import "strings"

type Field struct {
	Key         string   `json:"key"`
	Flag        string   `json:"flag"`
	Label       string   `json:"label"`
	LabelEN     string   `json:"label_en"`
	Type        string   `json:"type"`
	Group       string   `json:"group"`
	Default     string   `json:"default,omitempty"`
	Options     []Option `json:"options,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Help        string   `json:"help,omitempty"`
	HelpEN      string   `json:"help_en,omitempty"`
	Min         *float64 `json:"min,omitempty"`
	Max         *float64 `json:"max,omitempty"`
}

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

func f64(v float64) *float64 { return &v }

func Catalog() []Field {
	return []Field{
		{Key: "-m", Flag: "-m", Label: "扫描模式 / 插件", LabelEN: "Scan mode / plugins", Type: "multi", Group: "scan", Default: "all", Options: []Option{
			{Value: "all", Label: "all"}, {Value: "webscan", Label: "webscan"},
			{Value: "ssh", Label: "ssh"}, {Value: "smb", Label: "smb"}, {Value: "rdp", Label: "rdp"},
			{Value: "ftp", Label: "ftp"}, {Value: "mysql", Label: "mysql"}, {Value: "mssql", Label: "mssql"},
			{Value: "oracle", Label: "oracle"}, {Value: "postgresql", Label: "postgresql"},
			{Value: "redis", Label: "redis"}, {Value: "mongodb", Label: "mongodb"},
			{Value: "elasticsearch", Label: "elasticsearch"},
		}, Help: "对应 fscan -m；多选时以逗号拼接。选 all 表示默认全插件。", HelpEN: "Maps to fscan -m."},
		{Key: "-t", Flag: "-t", Label: "线程数", LabelEN: "Threads", Type: "number", Group: "scan", Default: "100", Min: f64(1), Max: f64(2000)},
		{Key: "-time", Flag: "-time", Label: "端口超时(秒)", LabelEN: "Port timeout (s)", Type: "number", Group: "scan", Default: "3", Min: f64(1), Max: f64(60)},
		{Key: "-wt", Flag: "-wt", Label: "Web 超时(秒)", LabelEN: "Web timeout (s)", Type: "number", Group: "web", Default: "5", Min: f64(1), Max: f64(120)},
		{Key: "-mt", Flag: "-mt", Label: "模块线程", LabelEN: "Module threads", Type: "number", Group: "scan", Default: "20", Min: f64(1), Max: f64(200)},
		{Key: "-np", Flag: "-np", Label: "跳过 Ping", LabelEN: "Skip ping", Type: "switch", Group: "scan"},
		{Key: "-ntp", Flag: "-ntp", Label: "跳过 TCP 探活", LabelEN: "Skip TCP probe", Type: "switch", Group: "scan"},
		{Key: "-nsp", Flag: "-nsp", Label: "跳过子网探活", LabelEN: "Skip subnet probe", Type: "switch", Group: "scan"},
		{Key: "-nobr", Flag: "-nobr", Label: "关闭弱口令检测", LabelEN: "Turn off weak-credential checks", Type: "switch", Group: "auth", Default: "true", Help: "默认关闭。请优先使用「弱口令检测」开关。", HelpEN: "Off by default. Prefer the first-class weak-credential switch."},
		{Key: "-nopoc", Flag: "-nopoc", Label: "关闭内置 POC 检测", LabelEN: "Turn off bundled POC checks", Type: "switch", Group: "web", Default: "true", Help: "默认关闭。请优先使用「POC 扫描」开关。仅开启 fscan 自带检查集，不提供攻击步骤或载荷。", HelpEN: "Off by default. Prefer the first-class POC scan switch. Bundled fscan checks only; no payloads are exposed."},
		{Key: "-pocname", Flag: "-pocname", Label: "POC 名称过滤", LabelEN: "POC name filter", Type: "text", Group: "web"},
		{Key: "-full", Flag: "-full", Label: "完整 POC", LabelEN: "Full POC set", Type: "switch", Group: "web"},
		{Key: "-num", Flag: "-num", Label: "POC 并发", LabelEN: "POC concurrency", Type: "number", Group: "web", Default: "20", Min: f64(1), Max: f64(100)},
		{Key: "-proxy", Flag: "-proxy", Label: "HTTP 代理", LabelEN: "HTTP proxy", Type: "text", Group: "web", Placeholder: "http://127.0.0.1:8080"},
		{Key: "-socks5", Flag: "-socks5", Label: "Socks5 代理", LabelEN: "Socks5 proxy", Type: "text", Group: "web", Placeholder: "socks5://127.0.0.1:1080"},
		{Key: "-cookie", Flag: "-cookie", Label: "Cookie", LabelEN: "Cookie", Type: "text", Group: "web"},
		{Key: "-ua", Flag: "-ua", Label: "User-Agent", LabelEN: "User-Agent", Type: "text", Group: "web"},
		{Key: "-max-redirect", Flag: "-max-redirect", Label: "最大跳转次数", LabelEN: "Max redirects", Type: "number", Group: "web", Default: "10", Min: f64(0), Max: f64(50)},
		{Key: "-user", Flag: "-user", Label: "用户名", LabelEN: "Username", Type: "text", Group: "auth"},
		{Key: "-pwd", Flag: "-pwd", Label: "密码", LabelEN: "Password", Type: "text", Group: "auth"},
		{Key: "-domain", Flag: "-domain", Label: "域", LabelEN: "Domain", Type: "text", Group: "auth"},
		{Key: "-retry", Flag: "-retry", Label: "重试次数", LabelEN: "Retries", Type: "number", Group: "scan", Default: "3", Min: f64(0), Max: f64(20)},
		{Key: "-rate", Flag: "-rate", Label: "发包速率限制", LabelEN: "Packet rate limit", Type: "number", Group: "advanced", Min: f64(0)},
		{Key: "-silent", Flag: "-silent", Label: "静默输出", LabelEN: "Silent", Type: "switch", Group: "advanced"},
		{Key: "extra", Flag: "extra", Label: "额外参数", LabelEN: "Extra args", Type: "text", Group: "advanced", Placeholder: "obscure flags only", Help: "逃生口；常用项请用上面的控件。", HelpEN: "Escape hatch for obscure flags only."},
	}
}

func Normalize(in map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range in {
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k == "" || v == "" {
			continue
		}
		out[k] = v
	}
	if m, ok := out["-m"]; ok && (m == "all" || m == "") {
		delete(out, "-m")
	}
	return out
}
