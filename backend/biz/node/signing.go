package node

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
)

// Node tokens are stored as hex SHA-256 hashes. The hash doubles as the
// HMAC key a node uses to sign its heartbeats and result envelopes, so the
// plaintext token never needs to be stored or sent over NATS.

// NewNodeToken returns a fresh plaintext token and its stored hash.
func NewNodeToken() (plain, hash string, err error) {
	b := make([]byte, 24)
	if _, err = rand.Read(b); err != nil {
		return "", "", err
	}
	plain = hex.EncodeToString(b)
	return plain, HashToken(plain), nil
}

// HashToken hashes a plaintext node token.
func HashToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

func hmacHex(key, msg string) string {
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte(msg))
	return hex.EncodeToString(m.Sum(nil))
}

// envelopeSigningString must match scanner/agent/sign.go.
func envelopeSigningString(envType string, taskID, nodeID uint, ts string, attempt int, data []byte) string {
	if attempt > 0 {
		return fmt.Sprintf("env|%s|%d|%d|%s|a%d|", envType, taskID, nodeID, ts, attempt) + string(data)
	}
	return fmt.Sprintf("env|%s|%d|%d|%s|", envType, taskID, nodeID, ts) + string(data)
}

func heartbeatSigningString(h *heartbeatPayload) string {
	s := fmt.Sprintf("hb|%d|%s|%s|%s|%s|%d", h.NodeID, h.Ts, h.Hostname, h.Version, h.IP, h.ActiveTasks)
	if len(h.Tasks) > 0 {
		s += "|" + strings.Join(h.Tasks, ",")
	}
	return s
}

func validSig(keyHash, msg, sig string) bool {
	if keyHash == "" || sig == "" {
		return false
	}
	want := hmacHex(keyHash, msg)
	return hmac.Equal([]byte(want), []byte(strings.ToLower(sig)))
}

// nodeKeyCache avoids a DB lookup per result message.
var nodeKeyCache = struct {
	sync.Mutex
	m map[uint]cachedKey
}{m: map[uint]cachedKey{}}

type cachedKey struct {
	hash string
	at   time.Time
}

func nodeKeyHash(db *gorm.DB, id uint) string {
	nodeKeyCache.Lock()
	if c, ok := nodeKeyCache.m[id]; ok && time.Since(c.at) < 30*time.Second {
		nodeKeyCache.Unlock()
		return c.hash
	}
	nodeKeyCache.Unlock()
	var n ScannerNode
	if err := db.Select("id", "token").First(&n, id).Error; err != nil {
		return ""
	}
	nodeKeyCache.Lock()
	nodeKeyCache.m[id] = cachedKey{hash: n.Token, at: time.Now()}
	nodeKeyCache.Unlock()
	return n.Token
}

// InvalidateNodeKey drops a cached key after token rotation or deletion.
func InvalidateNodeKey(id uint) {
	nodeKeyCache.Lock()
	delete(nodeKeyCache.m, id)
	nodeKeyCache.Unlock()
}

// MigrateNodeTokens hashes tokens left in plaintext by older versions
// (32 hex chars) so existing nodes keep working after the upgrade.
func MigrateNodeTokens(db *gorm.DB) {
	var nodes []ScannerNode
	if err := db.Select("id", "token").Find(&nodes).Error; err != nil {
		return
	}
	for _, n := range nodes {
		if len(n.Token) == 64 {
			continue
		}
		if err := db.Model(&ScannerNode{}).Where("id = ?", n.ID).Update("token", HashToken(n.Token)).Error; err == nil {
			log.Printf("node %d token migrated to hashed storage", n.ID)
		}
	}
}
