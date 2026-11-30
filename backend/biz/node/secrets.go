package node

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"log"
	"os"
	"strings"
	"sync"
)

// SecretKeys are settings that hold credentials. The settings API never
// returns their values, only whether they are set.
var SecretKeys = map[string]bool{
	"cloud.secret_id":  true,
	"cloud.secret_key": true,
	"ai.api_key":       true,
	// 机器人 Webhook 地址里带 access_token / key,同样只写不读
	"notify.dingtalk_webhook": true,
	"notify.dingtalk_secret":  true,
	"notify.feishu_webhook":   true,
	"notify.feishu_secret":    true,
	"notify.wecom_webhook":    true,
	"notify.webhook_url":      true,
	"notify.webhook_secret":   true,
}

// encryptedKeys are additionally encrypted at rest when
// NEXTASSETS_SECRET_KEY is configured.
var encryptedKeys = map[string]bool{
	"cloud.secret_id":  true,
	"cloud.secret_key": true,
	"ai.api_key":       true,
	"auth.jwt_secret":  true,

	"notify.dingtalk_webhook": true,
	"notify.dingtalk_secret":  true,
	"notify.feishu_webhook":   true,
	"notify.feishu_secret":    true,
	"notify.wecom_webhook":    true,
	"notify.webhook_url":      true,
	"notify.webhook_secret":   true,
}

const encPrefix = "enc:v1:"

var (
	aeadOnce sync.Once
	aead     cipher.AEAD
)

func getAEAD() cipher.AEAD {
	aeadOnce.Do(func() {
		k := os.Getenv("NEXTASSETS_SECRET_KEY")
		if k == "" {
			log.Printf("提示: 未设置 NEXTASSETS_SECRET_KEY,云凭证 / AI Key 将以明文存入数据库;生产环境建议设置")
			return
		}
		sum := sha256.Sum256([]byte(k))
		block, err := aes.NewCipher(sum[:])
		if err != nil {
			log.Printf("初始化配置加密失败: %v", err)
			return
		}
		aead, _ = cipher.NewGCM(block)
	})
	return aead
}

func encryptValue(key, v string) string {
	if v == "" || !encryptedKeys[key] || strings.HasPrefix(v, encPrefix) {
		return v
	}
	a := getAEAD()
	if a == nil {
		return v
	}
	nonce := make([]byte, a.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return v
	}
	ct := a.Seal(nonce, nonce, []byte(v), []byte(key))
	return encPrefix + base64.StdEncoding.EncodeToString(ct)
}

func decryptValue(key, v string) string {
	if !strings.HasPrefix(v, encPrefix) {
		return v
	}
	a := getAEAD()
	if a == nil {
		log.Printf("配置项 %s 已加密,但未设置 NEXTASSETS_SECRET_KEY,无法解密", key)
		return ""
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(v, encPrefix))
	if err != nil || len(raw) < a.NonceSize() {
		return ""
	}
	pt, err := a.Open(nil, raw[:a.NonceSize()], raw[a.NonceSize():], []byte(key))
	if err != nil {
		log.Printf("配置项 %s 解密失败(主密钥是否变更?)", key)
		return ""
	}
	return string(pt)
}

// MaskSecret renders a stored credential for display: "" when unset,
// otherwise a fixed mask plus the last 4 characters.
func MaskSecret(v string) string {
	if v == "" {
		return ""
	}
	r := []rune(v)
	if len(r) <= 8 {
		return "********"
	}
	return "********" + string(r[len(r)-4:])
}

// IsMasked reports whether a submitted value is the unchanged mask.
func IsMasked(v string) bool {
	return strings.HasPrefix(v, "********")
}
