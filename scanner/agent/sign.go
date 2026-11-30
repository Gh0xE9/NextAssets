package agent

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// Messages from a node are signed with HMAC-SHA256. The key is the hex
// SHA-256 of the node token: the platform stores only that hash, and the
// plaintext token never travels over NATS.

func signingKey(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return []byte(hex.EncodeToString(sum[:]))
}

func sign(key []byte, msg string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(msg))
	return hex.EncodeToString(m.Sum(nil))
}

// envelopeSigningString must match backend/biz/node/signing.go.
// attempt > 0 is bound into the signature (resumed / retried runs).
func envelopeSigningString(envType string, taskID, nodeID int64, ts string, attempt int, data []byte) string {
	if attempt > 0 {
		return fmt.Sprintf("env|%s|%d|%d|%s|a%d|", envType, taskID, nodeID, ts, attempt) + string(data)
	}
	return fmt.Sprintf("env|%s|%d|%d|%s|", envType, taskID, nodeID, ts) + string(data)
}

// heartbeatSigningString must match backend/biz/node/signing.go.
func heartbeatSigningString(h *Heartbeat) string {
	s := fmt.Sprintf("hb|%d|%s|%s|%s|%s|%d", h.NodeID, h.Ts, h.Hostname, h.Version, h.IP, h.ActiveTasks)
	if len(h.Tasks) > 0 {
		s += "|" + strings.Join(h.Tasks, ",")
	}
	return s
}

// buildEnvelope serialises data once, signs those exact bytes and embeds them.
func buildEnvelope(key []byte, envType string, taskID, nodeID int64, ts string, attempt int, data any) ([]byte, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	env := Envelope{
		Type:    envType,
		TaskID:  taskID,
		NodeID:  nodeID,
		Attempt: attempt,
		Ts:      ts,
		Data:    json.RawMessage(raw),
		Sig:     sign(key, envelopeSigningString(envType, taskID, nodeID, ts, attempt, raw)),
	}
	return json.Marshal(env)
}
