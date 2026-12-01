package mcp

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSanitizeSettingsOmitsSecretValues(t *testing.T) {
	in := map[string]string{
		"scan.default_threads":     "200",
		"platform.public_nats_url": "nats://127.0.0.1:14222",
		"cloud.secret_id":          "AKIDtencenttest000000",
		"cloud.secret_key":         "tencent-secret-value",
		"aws.access_key_id":        "AKIATESTONLY00000000",
		"aws.secret_access_key":    "wJalc/aws-secret-fixture",
		"ai.api_key":               "sk-fixture-openai-key",
		"recon.fofa_key":           "fofa-key-fixture",
		"recon.hunter_key":         "hunter-key-fixture",
		"recon.quake_key":          "quake-key-fixture",
		"notify.feishu_webhook":    "https://example.com/hook?token=feishu-secret",
		"auth.jwt_secret":          "should-not-appear",
		"auth.admin_password_hash": "should-not-appear",
	}
	out := SanitizeSettings(in)
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	secrets := []string{
		"AKIDtencenttest000000", "tencent-secret-value", "AKIATESTONLY00000000",
		"wJalc/aws-secret-fixture", "sk-fixture-openai-key", "fofa-key-fixture",
		"hunter-key-fixture", "quake-key-fixture", "feishu-secret", "should-not-appear",
	}
	for _, sec := range secrets {
		if strings.Contains(s, sec) {
			t.Fatalf("secret %q leaked in settings result: %s", sec, s)
		}
	}
	if _, ok := out["auth.jwt_secret"]; ok {
		t.Fatal("auth.* keys must be omitted")
	}
	for _, k := range []string{"cloud.secret_id", "cloud.secret_key", "aws.access_key_id", "aws.secret_access_key", "ai.api_key", "recon.fofa_key"} {
		m, ok := out[k].(map[string]any)
		if !ok {
			t.Fatalf("%s should be {configured: bool}, got %T", k, out[k])
		}
		if cfg, _ := m["configured"].(bool); !cfg {
			t.Fatalf("%s should report configured=true", k)
		}
	}
	if out["scan.default_threads"] != "200" {
		t.Fatalf("non-secret setting lost: %v", out["scan.default_threads"])
	}
}

func TestSanitizeJSONRedactsNATSTokenEvenWhenAllowToken(t *testing.T) {
	in := map[string]any{
		"id":         1,
		"token":      "node-enroll-token-once",
		"nats_token": "shared-nats-secret",
		"nats_url":   "nats://127.0.0.1:14222",
	}
	out := SanitizeJSON(in, true).(map[string]any)
	if out["token"] != "node-enroll-token-once" {
		t.Fatalf("one-time enroll token should be returned on create: %v", out["token"])
	}
	if s, ok := out["nats_token"].(string); ok && strings.Contains(s, "shared-nats-secret") {
		t.Fatal("nats_token leaked")
	}
	m, ok := out["nats_token"].(map[string]any)
	if !ok || m["configured"] != true {
		t.Fatalf("nats_token should be redacted to configured=true, got %v", out["nats_token"])
	}
}

func TestSanitizeJSONHidesTokenAfterCreation(t *testing.T) {
	out := SanitizeJSON(map[string]any{"token": "na_mcp_should-not-list"}, false).(map[string]any)
	if s, ok := out["token"].(string); ok {
		t.Fatalf("raw token listed: %s", s)
	}
}
