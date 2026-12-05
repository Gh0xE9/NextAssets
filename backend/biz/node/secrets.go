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

var SecretKeys = map[string]bool{
	"cloud.secret_id":   true,
	"cloud.secret_key":  true,
	"ai.api_key":        true,
	"scanner.image_url": true,

	"aws.access_key_id":        true,
	"aws.secret_access_key":    true,
	"cloud_account.secret_id":  true,
	"cloud_account.secret_key": true,

	"notify.dingtalk_webhook": true,
	"notify.dingtalk_secret":  true,
	"notify.feishu_webhook":   true,
	"notify.feishu_secret":    true,
	"notify.wecom_webhook":    true,
	"notify.webhook_url":      true,
	"notify.webhook_secret":   true,

	"recon.fofa_email": true,
	"recon.fofa_key":   true,
	"recon.hunter_key": true,
	"recon.quake_key":  true,

	"intel.qcc_key":        true,
	"intel.qcc_secret_key": true,
	"intel.tyc_token":      true,
}

var encryptedKeys = map[string]bool{
	"cloud.secret_id":   true,
	"cloud.secret_key":  true,
	"ai.api_key":        true,
	"auth.jwt_secret":   true,
	"scanner.image_url": true,

	"aws.access_key_id":        true,
	"aws.secret_access_key":    true,
	"cloud_account.secret_id":  true,
	"cloud_account.secret_key": true,

	"notify.dingtalk_webhook": true,
	"notify.dingtalk_secret":  true,
	"notify.feishu_webhook":   true,
	"notify.feishu_secret":    true,
	"notify.wecom_webhook":    true,
	"notify.webhook_url":      true,
	"notify.webhook_secret":   true,

	"recon.fofa_email": true,
	"recon.fofa_key":   true,
	"recon.hunter_key": true,
	"recon.quake_key":  true,

	"intel.qcc_key":        true,
	"intel.qcc_secret_key": true,
	"intel.tyc_token":      true,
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
			log.Printf("Notice: NEXTASSETS_SECRET_KEY is not set; cloud credentials and the AI key are stored in plaintext. Set it in production.")
			return
		}
		sum := sha256.Sum256([]byte(k))
		block, err := aes.NewCipher(sum[:])
		if err != nil {
			log.Printf("failed to initialize settings encryption: %v", err)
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
		log.Printf("setting %s is encrypted but NEXTASSETS_SECRET_KEY is not set; cannot decrypt", key)
		return ""
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(v, encPrefix))
	if err != nil || len(raw) < a.NonceSize() {
		return ""
	}
	pt, err := a.Open(nil, raw[:a.NonceSize()], raw[a.NonceSize():], []byte(key))
	if err != nil {
		log.Printf("failed to decrypt setting %s (was the master key changed?)", key)
		return ""
	}
	return string(pt)
}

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

func IsMasked(v string) bool {
	return strings.HasPrefix(v, "********")
}

func EncryptSetting(key, v string) string { return encryptValue(key, v) }

func DecryptSetting(key, v string) string { return decryptValue(key, v) }
