package agent

import (
	"fmt"
	"strings"
)

// SecretField is one masked or plain input on a secure-input card.
type SecretField struct {
	Key         string `json:"key"`
	LabelZh     string `json:"label_zh"`
	LabelEn     string `json:"label_en"`
	Secret      bool   `json:"secret"`
	Required    bool   `json:"required"`
	Placeholder string `json:"placeholder,omitempty"`
}

// SecretForm is a fixed, code-defined destination for secrets. The model can
// only pick a form id and non-secret parameters; it cannot choose where a
// secret is written. Every form writes through an existing registry tool, so
// encryption at rest and RBAC stay with the API.
type SecretForm struct {
	ID      string        `json:"id"`
	TitleZh string        `json:"title_zh"`
	TitleEn string        `json:"title_en"`
	Fields  []SecretField `json:"fields"`
	// Tool is the registry tool used to store the values. The form is offered
	// only when the user's registry contains it (so RBAC decides).
	Tool string `json:"-"`
	// Params lists non-secret parameters the model may pass.
	Params []string `json:"-"`
	build  func(params map[string]any, values map[string]string) (tool string, args map[string]any, err error)
}

func settingsForm(id, zh, en string, fields ...SecretField) *SecretForm {
	return &SecretForm{
		ID: id, TitleZh: zh, TitleEn: en, Fields: fields, Tool: "update_settings",
		build: func(_ map[string]any, values map[string]string) (string, map[string]any, error) {
			kv := map[string]any{}
			for _, f := range fields {
				if v := strings.TrimSpace(values[f.Key]); v != "" {
					kv[f.Key] = v
				}
			}
			if len(kv) == 0 {
				return "", nil, fmt.Errorf("nothing to save")
			}
			return "update_settings", map[string]any{"settings": kv}, nil
		},
	}
}

func cloudForm(id, provider, zh, en, idLabelZh, idLabelEn, keyLabelZh, keyLabelEn, idPlaceholder string) *SecretForm {
	return &SecretForm{
		ID: id, TitleZh: zh, TitleEn: en, Tool: "create_cloud_account",
		Params: []string{"account_id", "name", "region", "regions", "instance_type", "remark"},
		Fields: []SecretField{
			{Key: "secret_id", LabelZh: idLabelZh, LabelEn: idLabelEn, Secret: true, Required: true, Placeholder: idPlaceholder},
			{Key: "secret_key", LabelZh: keyLabelZh, LabelEn: keyLabelEn, Secret: true, Required: true},
		},
		build: func(params map[string]any, values map[string]string) (string, map[string]any, error) {
			sid, skey := strings.TrimSpace(values["secret_id"]), strings.TrimSpace(values["secret_key"])
			if sid == "" || skey == "" {
				return "", nil, fmt.Errorf("both fields are required")
			}
			if id := uintFrom(params["account_id"]); id > 0 {
				return "update_cloud_account", map[string]any{"id": id, "secret_id": sid, "secret_key": skey}, nil
			}
			args := map[string]any{"provider": provider, "secret_id": sid, "secret_key": skey}
			for _, k := range []string{"name", "region", "regions", "instance_type", "remark"} {
				if s, ok := params[k].(string); ok && strings.TrimSpace(s) != "" {
					args[k] = strings.TrimSpace(s)
				}
			}
			if _, ok := args["name"]; !ok {
				args["name"] = provider + "-assistant"
			}
			return "create_cloud_account", args, nil
		},
	}
}

// SecretForms is the complete list of places the assistant can collect a
// secret for.
var SecretForms = map[string]*SecretForm{}

func init() {
	for _, f := range []*SecretForm{
		cloudForm("tencent_cloud_account", "tencent", "接入腾讯云账号", "Connect a Tencent Cloud account", "SecretId", "SecretId", "SecretKey", "SecretKey", "AKID..."),
		cloudForm("aws_cloud_account", "aws", "接入 AWS 账号", "Connect an AWS account", "Access Key ID", "Access Key ID", "Secret Access Key", "Secret Access Key", "AKIA..."),
		settingsForm("fofa", "配置 FOFA API", "Configure the FOFA API",
			SecretField{Key: "recon.fofa_email", LabelZh: "FOFA 邮箱", LabelEn: "FOFA email", Required: true, Placeholder: "you@example.com"},
			SecretField{Key: "recon.fofa_key", LabelZh: "FOFA API Key", LabelEn: "FOFA API key", Secret: true, Required: true}),
		settingsForm("hunter", "配置 Hunter API", "Configure the Hunter API",
			SecretField{Key: "recon.hunter_key", LabelZh: "Hunter API Key", LabelEn: "Hunter API key", Secret: true, Required: true}),
		settingsForm("quake", "配置 Quake API", "Configure the Quake API",
			SecretField{Key: "recon.quake_key", LabelZh: "Quake Token", LabelEn: "Quake token", Secret: true, Required: true}),
		settingsForm("notify_dingtalk", "配置钉钉机器人", "Configure a DingTalk robot",
			SecretField{Key: "notify.dingtalk_webhook", LabelZh: "Webhook 地址", LabelEn: "Webhook URL", Secret: true, Required: true, Placeholder: "https://oapi.dingtalk.com/robot/send?access_token=..."},
			SecretField{Key: "notify.dingtalk_secret", LabelZh: "加签密钥(可选)", LabelEn: "Signing secret (optional)", Secret: true}),
		settingsForm("notify_feishu", "配置飞书机器人", "Configure a Feishu robot",
			SecretField{Key: "notify.feishu_webhook", LabelZh: "Webhook 地址", LabelEn: "Webhook URL", Secret: true, Required: true, Placeholder: "https://open.feishu.cn/open-apis/bot/v2/hook/..."},
			SecretField{Key: "notify.feishu_secret", LabelZh: "签名密钥(可选)", LabelEn: "Signing secret (optional)", Secret: true}),
		settingsForm("notify_wecom", "配置企业微信机器人", "Configure a WeCom robot",
			SecretField{Key: "notify.wecom_webhook", LabelZh: "Webhook 地址", LabelEn: "Webhook URL", Secret: true, Required: true, Placeholder: "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=..."}),
		settingsForm("notify_webhook", "配置通用 Webhook", "Configure a generic webhook",
			SecretField{Key: "notify.webhook_url", LabelZh: "Webhook 地址", LabelEn: "Webhook URL", Secret: true, Required: true},
			SecretField{Key: "notify.webhook_secret", LabelZh: "签名密钥(可选)", LabelEn: "Signing secret (optional)", Secret: true}),
	} {
		SecretForms[f.ID] = f
	}
}

func formIDs(available map[string]bool) []string {
	var ids []string
	for _, id := range []string{"tencent_cloud_account", "aws_cloud_account", "fofa", "hunter", "quake", "notify_dingtalk", "notify_feishu", "notify_wecom", "notify_webhook"} {
		if f := SecretForms[id]; f != nil && available[f.Tool] {
			ids = append(ids, id)
		}
	}
	return ids
}

func uintFrom(v any) uint {
	switch x := v.(type) {
	case float64:
		if x > 0 {
			return uint(x)
		}
	case int:
		if x > 0 {
			return uint(x)
		}
	case uint:
		return x
	case string:
		var n uint
		_, _ = fmt.Sscanf(strings.TrimSpace(x), "%d", &n)
		return n
	}
	return 0
}
