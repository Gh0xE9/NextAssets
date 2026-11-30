package data

import (
	"context"
	"log"
	"os"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

var (
	natsMu   sync.Mutex
	natsConn *nats.Conn
	natsJS   jetstream.JetStream
	natsOnce sync.Once
)

// NATSURL 从环境变量读取 NATS 地址
func NATSURL() string {
	if v := os.Getenv("NEXTASSETS_NATS_URL"); v != "" {
		return v
	}
	return "nats://127.0.0.1:4222"
}

// InitNATS 初始化 NATS 连接（后台重试，失败不 panic）
func InitNATS() {
	natsOnce.Do(func() {
		go connectNATS()
	})
}

// NATSConn 返回当前 NATS 连接（可能为 nil）
func NATSConn() *nats.Conn {
	natsMu.Lock()
	defer natsMu.Unlock()
	return natsConn
}

// JS 返回 JetStream 句柄（可能为 nil）
func JS() jetstream.JetStream {
	natsMu.Lock()
	defer natsMu.Unlock()
	return natsJS
}

func connectNATS() {
	url := NATSURL()
	for {
		opts := []nats.Option{
			nats.MaxReconnects(-1),
			nats.ReconnectWait(2 * time.Second),
			nats.Timeout(5 * time.Second),
			nats.ReconnectHandler(func(nc *nats.Conn) {
				log.Printf("NATS reconnected: %s", nc.ConnectedUrl())
				ensureStreams()
			}),
			nats.DisconnectErrHandler(func(nc *nats.Conn, err error) {
				log.Printf("NATS disconnected: %v", err)
			}),
		}
		// NATS 认证:与 nats-server 的 --auth(token)或 --user/--pass 对应
		// 节点级认证(auth callout)模式下平台以 NEXTASSETS_NATS_USER 登录(密码缺省取 NATS token)
		if u := os.Getenv("NEXTASSETS_NATS_USER"); u != "" {
			pass := os.Getenv("NEXTASSETS_NATS_PASSWORD")
			if pass == "" {
				pass = os.Getenv("NEXTASSETS_NATS_TOKEN")
			}
			opts = append(opts, nats.UserInfo(u, pass))
		} else if tok := os.Getenv("NEXTASSETS_NATS_TOKEN"); tok != "" {
			opts = append(opts, nats.Token(tok))
		}
		opts = append(opts, nats.Name("nextassets-platform"))
		nc, err := nats.Connect(url, opts...)
		if err != nil {
			log.Printf("NATS connection failed (%s): %v; retrying in 5s", url, err)
			time.Sleep(5 * time.Second)
			continue
		}
		natsMu.Lock()
		natsConn = nc
		if js, jerr := jetstream.New(nc); jerr == nil {
			natsJS = js
		} else {
			log.Printf("failed to initialize the JetStream handle: %v", jerr)
		}
		natsMu.Unlock()
		log.Printf("connected to NATS: %s", url)
		if err := ensureStreams(); err != nil {
			log.Printf("failed to initialize JetStream: %v", err)
		}
		return
	}
}

// ensureStreams 确保三个 JetStream 流存在
func ensureStreams() error {
	js := JS()
	if js == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	streams := []jetstream.StreamConfig{
		{
			Name:      "SCAN_TASKS",
			Subjects:  []string{"scan.tasks.>"},
			Retention: jetstream.WorkQueuePolicy,
		},
		{
			Name:      "SCAN_RESULTS",
			Subjects:  []string{"scan.results.>"},
			Retention: jetstream.InterestPolicy,
		},
		{
			Name:      "NODE_EVENTS",
			Subjects:  []string{"nodes.heartbeat.>"},
			Retention: jetstream.InterestPolicy,
		},
	}
	for _, sc := range streams {
		if _, err := js.CreateOrUpdateStream(ctx, sc); err != nil {
			return err
		}
	}
	log.Println("JetStream streams ready (SCAN_TASKS / SCAN_RESULTS / NODE_EVENTS)")
	return nil
}
