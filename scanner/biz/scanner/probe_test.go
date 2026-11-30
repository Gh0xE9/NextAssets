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
