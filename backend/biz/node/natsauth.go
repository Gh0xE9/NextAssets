package node

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	data "github.com/Gh0xE9/NextAssets/backend/db"
	"github.com/nats-io/jwt/v2"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nkeys"
	"gorm.io/gorm"
)

const (
	natsNodeUserPrefix = "node-"
	natsUserJWTTTL     = 15 * time.Minute 
)

func NATSAccount() string {
	if v := os.Getenv("NEXTASSETS_NATS_ACCOUNT"); v != "" {
		return v
	}
	return "NEXTASSETS"
}

func PerNodeNATS() bool { return os.Getenv("NEXTASSETS_NATS_CALLOUT_SEED") != "" }

func NodeNATSUser(id uint) string { return natsNodeUserPrefix + strconv.FormatUint(uint64(id), 10) }

func NodeInboxPrefix(id uint) string { return "_INBOX_node" + strconv.FormatUint(uint64(id), 10) }

func NodePermissions(id uint) jwt.Permissions {
	n := strconv.FormatUint(uint64(id), 10)
	durable := "scanner-node-" + n
	return jwt.Permissions{
		Pub: jwt.Permission{Allow: jwt.StringList{
			"scan.results." + n + ".>",
			"nodes.heartbeat." + n,
			"$JS.API.CONSUMER.CREATE.SCAN_TASKS." + durable + ".scan.tasks." + n,
			"$JS.API.CONSUMER.INFO.SCAN_TASKS." + durable,
			"$JS.API.CONSUMER.DELETE.SCAN_TASKS." + durable,
			"$JS.API.STREAM.NAMES",
			"$JS.ACK.SCAN_TASKS." + durable + ".>",
			"$JS.FC.SCAN_TASKS." + durable + ".>",
		}},
		Sub: jwt.Permission{Allow: jwt.StringList{
			"scan.cancel." + n + ".>",
			NodeInboxPrefix(id) + ".>",
		}},
	}
}

var (
	calloutOnce sync.Once
	sysMu       sync.Mutex
	sysConn     *nats.Conn
)

func StartNATSAuthCallout(db *gorm.DB) {
	seed := os.Getenv("NEXTASSETS_NATS_CALLOUT_SEED")
	if seed == "" {
		log.Println("NATS: NEXTASSETS_NATS_CALLOUT_SEED is not set; nodes use the shared token mode")
		return
	}
	kp, err := nkeys.FromSeed([]byte(seed))
	if err != nil {
		log.Printf("NATS: invalid NEXTASSETS_NATS_CALLOUT_SEED: %v", err)
		return
	}
	if pub, _ := kp.PublicKey(); !strings.HasPrefix(pub, "A") {
		log.Printf("NATS: NEXTASSETS_NATS_CALLOUT_SEED must be an account seed (starting with SA)")
		return
	}
	calloutOnce.Do(func() {
		go func() {
			for {
				nc := data.NATSConn()
				if nc == nil || !nc.IsConnected() {
					time.Sleep(time.Second)
					continue
				}
				if _, err := nc.QueueSubscribe("$SYS.REQ.USER.AUTH", "nextassets-auth", func(m *nats.Msg) {
					handleAuthRequest(db, kp, m)
				}); err != nil {
					log.Printf("NATS: failed to register the auth callout: %v; retrying in 5s", err)
					time.Sleep(5 * time.Second)
					continue
				}
				pub, _ := kp.PublicKey()
				log.Printf("NATS: per-node auth callout enabled (issuer=%s, account=%s)", pub, NATSAccount())
				return
			}
		}()
	})
}

func handleAuthRequest(db *gorm.DB, kp nkeys.KeyPair, m *nats.Msg) {
	rc, err := jwt.DecodeAuthorizationRequestClaims(string(m.Data))
	if err != nil {
		log.Printf("NATS: failed to parse auth request: %v", err)
		return
	}
	respond := func(userJWT, errMsg string) {
		resp := jwt.NewAuthorizationResponseClaims(rc.UserNkey)
		resp.Audience = rc.Server.ID
		resp.Jwt = userJWT
		resp.Error = errMsg
		tok, err := resp.Encode(kp)
		if err != nil {
			log.Printf("NATS: failed to sign auth response: %v", err)
			return
		}
		_ = m.Respond([]byte(tok))
	}
	user := rc.ConnectOptions.Username
	id, ok := parseNodeUser(user)
	if !ok {
		log.Printf("NATS: rejected unknown user %q (from %s)", user, rc.ClientInformation.Host)
		respond("", "unknown user")
		return
	}
	var n ScannerNode
	if err := db.Select("id", "token").First(&n, id).Error; err != nil {
		log.Printf("NATS: rejected %s (node does not exist, from %s)", user, rc.ClientInformation.Host)
		respond("", "node not found")
		return
	}
	sum := sha256.Sum256([]byte(rc.ConnectOptions.Password))
	if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(n.Token)) != 1 {
		log.Printf("NATS: rejected %s (token mismatch, from %s)", user, rc.ClientInformation.Host)
		respond("", "bad credentials")
		return
	}
	uc := jwt.NewUserClaims(rc.UserNkey)
	uc.Name = user
	uc.Audience = NATSAccount()
	uc.Expires = time.Now().Add(natsUserJWTTTL).Unix()
	uc.Permissions = NodePermissions(n.ID)
	ujwt, err := uc.Encode(kp)
	if err != nil {
		respond("", "internal error")
		return
	}
	respond(ujwt, "")
}

func parseNodeUser(u string) (uint, bool) {
	if !strings.HasPrefix(u, natsNodeUserPrefix) {
		return 0, false
	}
	v, err := strconv.ParseUint(strings.TrimPrefix(u, natsNodeUserPrefix), 10, 32)
	if err != nil || v == 0 {
		return 0, false
	}
	return uint(v), true
}

func sysNATS() *nats.Conn {
	pass := os.Getenv("NEXTASSETS_NATS_SYS_PASSWORD")
	if pass == "" {
		return nil
	}
	sysMu.Lock()
	defer sysMu.Unlock()
	if sysConn != nil && !sysConn.IsClosed() {
		return sysConn
	}
	user := os.Getenv("NEXTASSETS_NATS_SYS_USER")
	if user == "" {
		user = "sys"
	}
	nc, err := nats.Connect(data.NATSURL(), nats.UserInfo(user, pass), nats.Name("nextassets-sys"), nats.MaxReconnects(-1))
	if err != nil {
		log.Printf("NATS: system account connection failed: %v", err)
		return nil
	}
	sysConn = nc
	return nc
}

func KickNodeConnections(id uint) int {
	if !PerNodeNATS() {
		return 0
	}
	nc := sysNATS()
	if nc == nil {
		return -1
	}
	user := NodeNATSUser(id)
	req, _ := json.Marshal(map[string]any{"user": user, "limit": 1024})
	inbox := nats.NewInbox()
	sub, err := nc.SubscribeSync(inbox)
	if err != nil {
		return -1
	}
	defer sub.Unsubscribe()
	if err := nc.PublishRequest("$SYS.REQ.SERVER.PING.CONNZ", inbox, req); err != nil {
		return -1
	}
	kicked := 0
	deadline := time.Now().Add(1500 * time.Millisecond)
	for {
		msg, err := sub.NextMsg(time.Until(deadline))
		if err != nil {
			break
		}
		var r struct {
			Server struct {
				ID string `json:"id"`
			} `json:"server"`
			Data struct {
				Conns []struct {
					Cid  uint64 `json:"cid"`
					User string `json:"authorized_user"`
				} `json:"connections"`
			} `json:"data"`
		}
		if json.Unmarshal(msg.Data, &r) != nil || r.Server.ID == "" {
			continue
		}
		for _, c := range r.Data.Conns {
			if c.User != "" && c.User != user {
				continue
			}
			body, _ := json.Marshal(map[string]any{"cid": c.Cid})
			if _, err := nc.Request(fmt.Sprintf("$SYS.REQ.SERVER.%s.KICK", r.Server.ID), body, 2*time.Second); err == nil {
				kicked++
			}
		}
	}
	log.Printf("NATS: disconnected %[2]d connection(s) of node %[1]s", user, kicked)
	return kicked
}

func CancelSubject(nodeID *uint, taskID uint) string {
	var n uint
	if nodeID != nil {
		n = *nodeID
	}
	return fmt.Sprintf("scan.cancel.%d.%d", n, taskID)
}

func subjectNode(subject string) (uint, bool) {
	parts := strings.Split(subject, ".")
	if len(parts) != 4 {
		return 0, false
	}
	v, err := strconv.ParseUint(parts[2], 10, 32)
	if err != nil {
		return 0, false
	}
	return uint(v), true
}

func GenerateCalloutKey() (seed, pub string, err error) {
	kp, err := nkeys.CreateAccount()
	if err != nil {
		return "", "", err
	}
	s, err := kp.Seed()
	if err != nil {
		return "", "", err
	}
	p, err := kp.PublicKey()
	return string(s), p, err
}
