package scanner

import (
	"bytes"
	"context"
	"crypto/tls"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Service identification uses only harmless, read-only protocol probes:
// read the greeting a server sends on connect, or send the same request a
// normal client would (HTTP GET, TLS ClientHello, Redis PING). No payloads,
// no authentication attempts, no state-changing commands.

type serviceInfo struct {
	Service  string // ssh, http, https, redis, mysql ...
	Protocol string // tcp / http / https / tls
	Product  string
	Version  string
	Banner   string
	TLS      bool
	Unauth   bool // service answered a read-only probe without authentication
}

var bannerRules = []struct {
	re      *regexp.Regexp
	service string
	product string
}{
	{regexp.MustCompile(`^SSH-[\d.]+-(\S+)`), "ssh", ""},
	{regexp.MustCompile(`(?i)^220[ -].*\bftp\b`), "ftp", ""},
	{regexp.MustCompile(`(?i)^220[ -].*(smtp|esmtp|postfix|exim|sendmail)`), "smtp", ""},
	{regexp.MustCompile(`(?i)^\+OK.*\b(pop3|dovecot|ready)`), "pop3", ""},
	{regexp.MustCompile(`(?i)^\* OK.*\bIMAP`), "imap", ""},
	{regexp.MustCompile(`^RFB \d{3}\.\d{3}`), "vnc", ""},
	{regexp.MustCompile(`(?i)^-ERR.*redis|^-NOAUTH|^-DENIED`), "redis", "Redis"},
	{regexp.MustCompile(`(?s)^.{4}\x0a(\d+\.\d+\.\d+[\w.-]*)\x00`), "mysql", "MySQL"},
	{regexp.MustCompile(`(?i)^220 .*`), "ftp", ""},
	{regexp.MustCompile(`(?i)^AMQP`), "amqp", "RabbitMQ"},
	{regexp.MustCompile(`(?i)^INFO \{"server_id"`), "nats", "NATS"},
}

var wellKnown = map[int]string{
	21: "ftp", 22: "ssh", 23: "telnet", 25: "smtp", 53: "dns", 80: "http", 110: "pop3",
	135: "msrpc", 139: "netbios-ssn", 143: "imap", 389: "ldap", 443: "https", 445: "smb",
	465: "smtps", 587: "submission", 636: "ldaps", 873: "rsync", 993: "imaps", 995: "pop3s",
	1433: "mssql", 1521: "oracle", 2049: "nfs", 2375: "docker", 2379: "etcd", 3306: "mysql",
	3389: "rdp", 4222: "nats", 5432: "postgresql", 5672: "amqp", 5900: "vnc", 6379: "redis",
	7687: "neo4j", 8080: "http", 8443: "https", 9000: "http", 9042: "cassandra", 9092: "kafka",
	9200: "elasticsearch", 11211: "memcached", 15672: "http", 27017: "mongodb",
}

// identify connects to ip:port and works out what is listening.
func identify(ctx context.Context, ip string, port int, timeout time.Duration) serviceInfo {
	addr := net.JoinHostPort(ip, strconv.Itoa(port))
	info := serviceInfo{Protocol: "tcp"}

	// 1) Server-first protocols: wait briefly for a greeting.
	if banner := readGreeting(ctx, addr, timeout); banner != "" {
		info.Banner = banner
		for _, r := range bannerRules {
			if m := r.re.FindStringSubmatch(banner); m != nil {
				info.Service = r.service
				info.Product = r.product
				if len(m) > 1 {
					if r.service == "ssh" {
						info.Product = m[1]
					} else {
						info.Version = m[1]
					}
				}
				break
			}
		}
		if info.Service == "" {
			info.Service = guessByPort(port)
		}
		return info
	}

	// 2) Client-first: plain HTTP.
	if resp := sendAndRead(ctx, addr, timeout, []byte("GET / HTTP/1.0\r\nHost: "+ip+"\r\nUser-Agent: NextAssets\r\nAccept: */*\r\n\r\n"), false); bytes.HasPrefix(resp, []byte("HTTP/")) {
		info.Service, info.Protocol, info.Banner = "http", "http", firstLines(resp, 12)
		return info
	}

	// 3) TLS handshake; if it works, try HTTP inside it.
	if ok := tlsHandshake(ctx, addr, timeout); ok {
		info.TLS = true
		info.Protocol = "tls"
		if resp := sendAndRead(ctx, addr, timeout, []byte("GET / HTTP/1.0\r\nHost: "+ip+"\r\nUser-Agent: NextAssets\r\n\r\n"), true); bytes.HasPrefix(resp, []byte("HTTP/")) {
			info.Service, info.Protocol, info.Banner = "https", "https", firstLines(resp, 12)
			return info
		}
		info.Service = guessByPort(port)
		if info.Service == "" || info.Service == "http" {
			info.Service = "tls"
		}
		return info
	}

	// 4) Redis answers PING with +PONG only when no password is required.
	if resp := sendAndRead(ctx, addr, timeout, []byte("PING\r\n"), false); len(resp) > 0 {
		s := string(resp)
		switch {
		case strings.HasPrefix(s, "+PONG"):
			info.Service, info.Product, info.Unauth = "redis", "Redis", true
		case strings.HasPrefix(s, "-NOAUTH"), strings.Contains(s, "Authentication required"):
			info.Service, info.Product = "redis", "Redis"
		}
		if info.Service != "" {
			info.Banner = firstLines(resp, 3)
			return info
		}
	}

	info.Service = guessByPort(port)
	return info
}

func guessByPort(port int) string {
	if s, ok := wellKnown[port]; ok {
		return s
	}
	return "unknown"
}

func dial(ctx context.Context, addr string, timeout time.Duration) (net.Conn, error) {
	d := net.Dialer{Timeout: timeout}
	return d.DialContext(ctx, "tcp", addr)
}

func readGreeting(ctx context.Context, addr string, timeout time.Duration) string {
	c, err := dial(ctx, addr, timeout)
	if err != nil {
		return ""
	}
	defer c.Close()
	wait := timeout
	if wait > 2*time.Second {
		wait = 2 * time.Second
	}
	_ = c.SetReadDeadline(time.Now().Add(wait))
	buf := make([]byte, 1024)
	n, _ := c.Read(buf)
	if n <= 0 {
		return ""
	}
	return sanitize(buf[:n])
}

func sendAndRead(ctx context.Context, addr string, timeout time.Duration, req []byte, useTLS bool) []byte {
	c, err := dial(ctx, addr, timeout)
	if err != nil {
		return nil
	}
	if useTLS {
		tc := tls.Client(c, &tls.Config{InsecureSkipVerify: true}) //nolint:gosec // asset discovery must accept self-signed certs
		_ = tc.SetDeadline(time.Now().Add(timeout))
		if err := tc.Handshake(); err != nil {
			c.Close()
			return nil
		}
		c = tc
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(timeout))
	if _, err := c.Write(req); err != nil {
		return nil
	}
	buf := make([]byte, 8192)
	n, _ := c.Read(buf)
	if n <= 0 {
		return nil
	}
	return buf[:n]
}

func tlsHandshake(ctx context.Context, addr string, timeout time.Duration) bool {
	c, err := dial(ctx, addr, timeout)
	if err != nil {
		return false
	}
	defer c.Close()
	tc := tls.Client(c, &tls.Config{InsecureSkipVerify: true}) //nolint:gosec
	_ = tc.SetDeadline(time.Now().Add(timeout))
	return tc.Handshake() == nil
}

func firstLines(b []byte, n int) string {
	lines := strings.SplitN(string(b), "\n", n+1)
	if len(lines) > n {
		lines = lines[:n]
	}
	return sanitize([]byte(strings.Join(lines, "\n")))
}

// sanitize keeps printable text so binary greetings stay readable in the UI.
func sanitize(b []byte) string {
	var sb strings.Builder
	for _, r := range string(b) {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			sb.WriteRune(r)
		case r < 0x20 || r == 0x7f || r == 0xfffd:
			sb.WriteRune('.')
		default:
			sb.WriteRune(r)
		}
	}
	return strings.TrimSpace(sb.String())
}
