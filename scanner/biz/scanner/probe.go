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

type serviceInfo struct {
	Service  string
	Protocol string
	Product  string
	Version  string
	Banner   string
	TLS      bool
	Unauth   bool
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
	// HTTPS-alternate ports commonly used by cPanel / Cloudflare / admin UIs
	2053: "https", 2083: "https", 2087: "https", 2096: "https",
	4443: "https", 7443: "https", 9443: "https", 10443: "https",
}

// httpsAltPorts are ports we treat as HTTPS when a TLS handshake succeeds,
// even if the HTTP response is empty or non-HTTP.
var httpsAltPorts = map[int]bool{
	443: true, 2053: true, 2083: true, 2087: true, 2096: true,
	4443: true, 7443: true, 8443: true, 9443: true, 10443: true,
}

func serviceAfterTLS(port int, httpOverTLS bool) string {
	if httpOverTLS {
		return "https"
	}
	s := guessByPort(port)
	if s == "http" || s == "https" || httpsAltPorts[port] {
		return "https"
	}
	if s == "" || s == "unknown" {
		return "tls"
	}
	return s
}

func identify(ctx context.Context, ip string, port int, timeout time.Duration, domain ...string) serviceInfo {
	addr := net.JoinHostPort(ip, strconv.Itoa(port))
	sni := ""
	if len(domain) > 0 && net.ParseIP(domain[0]) == nil {
		sni = strings.TrimSpace(domain[0])
	}
	tlsHost := ip
	if sni != "" {
		tlsHost = sni
	}
	info := serviceInfo{Protocol: "tcp"}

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

	var plainHTTP []byte
	if resp := sendAndRead(ctx, addr, timeout, []byte("GET / HTTP/1.0\r\nHost: "+ip+"\r\nUser-Agent: NextAssets\r\nAccept: */*\r\n\r\n"), false); bytes.HasPrefix(resp, []byte("HTTP/")) {
		if !wantsTLS(resp) {
			info.Service, info.Protocol, info.Banner = "http", "http", firstLines(resp, 12)
			return info
		}
		plainHTTP = resp
	}

	if ok := tlsHandshake(ctx, addr, timeout, sni); ok {
		info.TLS = true
		info.Protocol = "tls"
		if resp := sendAndRead(ctx, addr, timeout, []byte("GET / HTTP/1.0\r\nHost: "+tlsHost+"\r\nUser-Agent: NextAssets\r\n\r\n"), true, sni); bytes.HasPrefix(resp, []byte("HTTP/")) {
			info.Service, info.Protocol, info.Banner = "https", "https", firstLines(resp, 12)
			return info
		}
		info.Service = serviceAfterTLS(port, false)
		if info.Service == "https" {
			info.Protocol = "https"
		}
		return info
	}
	if plainHTTP != nil {
		info.Service, info.Protocol, info.Banner = "http", "http", firstLines(plainHTTP, 12)
		return info
	}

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

var tlsRequiredMarkers = [][]byte{
	[]byte("The plain HTTP request was sent to HTTPS port"),
	[]byte("Client sent an HTTP request to an HTTPS server"),
	[]byte("This combination of host and port requires TLS"),
}

func wantsTLS(resp []byte) bool {
	for _, m := range tlsRequiredMarkers {
		if bytes.Contains(resp, m) {
			return true
		}
	}
	return false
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

func sendAndRead(ctx context.Context, addr string, timeout time.Duration, req []byte, useTLS bool, sni ...string) []byte {
	c, err := dial(ctx, addr, timeout)
	if err != nil {
		return nil
	}
	if useTLS {
		tc := tls.Client(c, tlsConfig(sni...)) //nolint:gosec // asset discovery must accept self-signed certs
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

func tlsConfig(sni ...string) *tls.Config {
	cfg := &tls.Config{InsecureSkipVerify: true} //nolint:gosec // asset discovery must accept self-signed certs
	if len(sni) > 0 && sni[0] != "" {
		cfg.ServerName = sni[0]
	}
	return cfg
}

func tlsHandshake(ctx context.Context, addr string, timeout time.Duration, sni ...string) bool {
	c, err := dial(ctx, addr, timeout)
	if err != nil {
		return false
	}
	defer c.Close()
	tc := tls.Client(c, tlsConfig(sni...))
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
