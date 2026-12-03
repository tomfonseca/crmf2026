package httpapi_test

import (
	"bufio"
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/httpapi"
)

func startDeviceServer(t *testing.T, next http.Handler, l httpapi.DeviceIngressLimits, encrypted bool) (string, *http.Client, *httpapi.DeviceServer) {
	t.Helper()
	g, e := httpapi.NewDeviceIngress(next, nil, l)
	if e != nil {
		t.Fatal(e)
	}
	server, e := httpapi.NewDeviceServer(g)
	if e != nil {
		t.Fatal(e)
	}
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	client := &http.Client{Timeout: 3 * time.Second}
	var cfg *tls.Config
	if encrypted {
		seed := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		cfg = seed.TLS.Clone()
		client = seed.Client()
		client.Timeout = 3 * time.Second
		seed.Close()
	}
	done := make(chan error, 1)
	go func() {
		if encrypted {
			done <- server.ServeTLS(listener, cfg)
		} else {
			done <- server.Serve(listener)
		}
	}()
	t.Cleanup(func() {
		_ = server.Close()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("server did not stop")
		}
		client.CloseIdleConnections()
	})
	scheme := "http"
	if encrypted {
		scheme = "https"
	}
	return scheme + "://" + listener.Addr().String(), client, server
}
func TestDeviceIngressConcurrencyAndContextDeadline(t *testing.T) {
	l := httpapi.DefaultDeviceIngressLimits()
	l.Concurrent = 1
	l.ConcurrentPerIP = 1
	entered := make(chan struct{})
	release := make(chan struct{})
	finished := make(chan struct{})
	g, e := httpapi.NewDeviceIngress(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { close(entered); <-release; w.WriteHeader(204) }), nil, l)
	if e != nil {
		t.Fatal(e)
	}
	go func() { deviceRequest(g, "192.0.2.1"); close(finished) }()
	<-entered
	if deviceRequest(g, "192.0.2.2").Code != 429 {
		close(release)
		t.Fatal("global concurrency unbounded")
	}
	close(release)
	<-finished
	l = httpapi.DefaultDeviceIngressLimits()
	l.ReadHeaderTimeout = time.Millisecond
	l.ReadTimeout = time.Millisecond
	l.RequestTimeout = 10 * time.Millisecond
	l.WriteTimeout = 100 * time.Millisecond
	g, e = httpapi.NewDeviceIngress(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		if r.Context().Err() != context.DeadlineExceeded {
			t.Error("wrong cancellation")
		}
		w.WriteHeader(503)
	}), nil, l)
	if e != nil {
		t.Fatal(e)
	}
	start := time.Now()
	if deviceRequest(g, "192.0.2.1").Code != 503 || time.Since(start) > time.Second {
		t.Fatal("work context not bounded")
	}
}
func TestDeviceServerTLSRetainsActualState(t *testing.T) {
	url, client, _ := startDeviceServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || r.TLS.Version != tls.VersionTLS13 {
			w.WriteHeader(500)
			return
		}
		w.WriteHeader(204)
	}), httpapi.DefaultDeviceIngressLimits(), true)
	resp, e := client.Post(url+"/fixture", "application/json", strings.NewReader("{}"))
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 204 || resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("TLS state lost or unsafe transport")
	}
}
func shortDeviceLimits() httpapi.DeviceIngressLimits {
	l := httpapi.DefaultDeviceIngressLimits()
	l.ReadHeaderTimeout = 100 * time.Millisecond
	l.ReadTimeout = 200 * time.Millisecond
	l.RequestTimeout = 300 * time.Millisecond
	l.WriteTimeout = 500 * time.Millisecond
	l.IdleTimeout = 200 * time.Millisecond
	return l
}
func TestDeviceServerBoundsSlowHeadersBodiesAndLargeHeaders(t *testing.T) {
	l := shortDeviceLimits()
	url, _, _ := startDeviceServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, e := io.Copy(io.Discard, r.Body)
		if e != nil {
			w.WriteHeader(400)
			return
		}
		w.WriteHeader(204)
	}), l, false)
	address := strings.TrimPrefix(url, "http://")
	for _, request := range []string{"POST /fixture HTTP/1.1\r\nHost:", "POST /fixture HTTP/1.1\r\nHost: fixture\r\nContent-Length: 100\r\n\r\nx", "GET /fixture HTTP/1.1\r\nHost: fixture\r\nX-Large: " + strings.Repeat("x", 32768) + "\r\n\r\n"} {
		c, e := net.DialTimeout("tcp", address, time.Second)
		if e != nil {
			t.Fatal(e)
		}
		if c.SetDeadline(time.Now().Add(2*time.Second)) != nil {
			t.Fatal("client deadline")
		}
		start := time.Now()
		_, _ = io.WriteString(c, request)
		response, e := http.ReadResponse(bufio.NewReader(c), nil)
		if e == nil {
			_ = response.Body.Close()
			if response.StatusCode < 400 {
				t.Fatal("incomplete/oversized request admitted")
			}
		}
		_ = c.Close()
		if time.Since(start) > time.Second {
			t.Fatal("server did not enforce I/O bound")
		}
	}
}
func TestDeviceServerConnectionCapAndShutdownUnblockAccept(t *testing.T) {
	l := httpapi.DefaultDeviceIngressLimits()
	l.Concurrent = 1
	l.ConcurrentPerIP = 1
	l.Connections = 1
	l.ConnectionsPerMinute = 2
	url, _, s := startDeviceServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }), l, false)
	address := strings.TrimPrefix(url, "http://")
	first, e := net.DialTimeout("tcp", address, time.Second)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = first.Close() }()
	_, _ = io.WriteString(first, "POST /fixture HTTP/1.1\r\nHost:")
	// A second TCP connect may enter the kernel backlog, but cannot enter the HTTP
	// parser until the sole accepted-connection permit is returned.
	second, e := net.DialTimeout("tcp", address, time.Second)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = second.Close() }()
	_, _ = io.WriteString(second, "GET /fixture HTTP/1.1\r\nHost: fixture\r\nConnection: close\r\n\r\n")
	_ = second.SetReadDeadline(time.Now().Add(80 * time.Millisecond))
	var b [1]byte
	if _, e = second.Read(b[:]); e == nil {
		t.Fatal("connection cap bypassed")
	}
	_ = first.Close()
	_ = second.SetReadDeadline(time.Now().Add(time.Second))
	resp, e := http.ReadResponse(bufio.NewReader(second), nil)
	if e != nil {
		t.Fatal("released connection permit not reusable")
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 204 {
		t.Fatal("wrong admitted response")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if e = s.Shutdown(ctx); e != nil {
		t.Fatal("shutdown blocked by accept")
	}
}
