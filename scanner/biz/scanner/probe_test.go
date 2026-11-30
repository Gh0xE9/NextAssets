package scanner

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestIdentifyHTTPSPortAnsweringPlainHTTPError(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	host, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	info := identify(context.Background(), host, port, 3*time.Second)
	if info.Service != "https" || !info.TLS {
		t.Fatalf("expected https with TLS, got service=%q tls=%v", info.Service, info.TLS)
	}
}

func TestIdentifyPlainHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	host, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	info := identify(context.Background(), host, port, 3*time.Second)
	if info.Service != "http" || info.TLS {
		t.Fatalf("expected plain http, got service=%q tls=%v", info.Service, info.TLS)
	}
}

func TestTLSConfigUsesSNI(t *testing.T) {
	if got := tlsConfig("example.com").ServerName; got != "example.com" {
		t.Fatalf("expected SNI example.com, got %q", got)
	}
	if got := tlsConfig().ServerName; got != "" {
		t.Fatalf("expected empty SNI, got %q", got)
	}
}

func TestWithSNI(t *testing.T) {
	c := withSNI(newHTTPClient(time.Second), "example.com")
	tr := c.Transport.(*http.Transport)
	if tr.TLSClientConfig.ServerName != "example.com" {
		t.Fatalf("expected SNI example.com, got %q", tr.TLSClientConfig.ServerName)
	}
	if ip := withSNI(newHTTPClient(time.Second), "1.2.3.4"); ip.Transport.(*http.Transport).TLSClientConfig.ServerName != "" {
		t.Fatal("IP vhost must not set SNI")
	}
}

func TestServiceAfterTLS(t *testing.T) {
	if got := serviceAfterTLS(2083, true); got != "https" {
		t.Fatalf("HTTP over TLS on 2083: %s", got)
	}
	if got := serviceAfterTLS(2083, false); got != "https" {
		t.Fatalf("TLS handshake on 2083 should still be https, got %s", got)
	}
	if got := serviceAfterTLS(2087, false); got != "https" {
		t.Fatalf("TLS handshake on 2087 should be https, got %s", got)
	}
	if got := serviceAfterTLS(443, false); got != "https" {
		t.Fatalf("443: %s", got)
	}
	if got := serviceAfterTLS(12345, false); got != "tls" {
		t.Fatalf("unknown port with TLS should be tls, got %s", got)
	}
	if got := serviceAfterTLS(465, false); got != "smtps" {
		t.Fatalf("known non-HTTP TLS port should keep its name, got %s", got)
	}
}
