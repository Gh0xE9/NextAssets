package node

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNotifySignatures(t *testing.T) {
	var got map[string]any
	var hdr http.Header
	var query map[string][]string
	var raw []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ = io.ReadAll(r.Body)
		hdr, query = r.Header, r.URL.Query()
		got = map[string]any{}
		_ = json.Unmarshal(raw, &got)
		w.Write([]byte(`{"errcode":0,"code":0}`))
	}))
	defer srv.Close()
	msg := TestNotifyMessage("zh")

	if err := sendDingTalk(srv.URL+"/robot?access_token=x", "SECdemo", msg); err != nil {
		t.Fatal(err)
	}
	ts := query["timestamp"][0]
	m := hmac.New(sha256.New, []byte("SECdemo"))
	m.Write([]byte(ts + "\nSECdemo"))
	if query["sign"][0] != base64.StdEncoding.EncodeToString(m.Sum(nil)) || query["access_token"][0] != "x" {
		t.Fatalf("dingtalk sign mismatch: %v", query)
	}
	if got["msgtype"] != "markdown" {
		t.Fatalf("dingtalk body: %v", got)
	}

	if err := sendFeishu(srv.URL, "fs", msg); err != nil {
		t.Fatal(err)
	}
	m = hmac.New(sha256.New, []byte(got["timestamp"].(string)+"\nfs"))
	if got["sign"] != base64.StdEncoding.EncodeToString(m.Sum(nil)) {
		t.Fatalf("feishu sign mismatch")
	}

	if err := sendWebhook(srv.URL, "wh", msg); err != nil {
		t.Fatal(err)
	}
	m = hmac.New(sha256.New, []byte("wh"))
	m.Write([]byte(hdr.Get("X-NextAssets-Timestamp") + "." + string(raw)))
	if hdr.Get("X-NextAssets-Signature") != "sha256="+hex.EncodeToString(m.Sum(nil)) || got["event"] != "test" {
		t.Fatalf("webhook sig mismatch")
	}
}

func TestNotifyErrorsAndURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"errcode":310000,"errmsg":"sign not match"}`))
	}))
	defer srv.Close()
	if err := sendWeCom(srv.URL, TestNotifyMessage("zh")); err == nil {
		t.Fatal("expected errcode failure")
	}
	for _, bad := range []string{"file:///etc/passwd", "gopher://x", "http://user:pw@host/x", "notaurl"} {
		if ValidateWebhookURL(bad) == nil {
			t.Fatalf("should reject %s", bad)
		}
	}
	if ValidateWebhookURL("https://oapi.dingtalk.com/robot/send?access_token=x") != nil {
		t.Fatal("should accept dingtalk url")
	}
	// 错误信息里不回显令牌
	u := "https://open.feishu.cn/open-apis/bot/v2/hook/secret-token-123?x=key-456"
	s := sanitizeURLErr(errors.New(`Post "`+u+`": dial tcp: refused`), u)
	if strings.Contains(s, "secret-token-123") || strings.Contains(s, "key-456") {
		t.Fatalf("token leaked: %s", s)
	}
}
