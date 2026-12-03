package httpapi_test

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/httpapi"
)

func TestDeviceIngressPerIPConcurrencyAndPermitRelease(t *testing.T) {
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	done := make(chan struct{}, 2)
	g, e := httpapi.NewDeviceIngress(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { entered <- struct{}{}; <-release; w.WriteHeader(204) }), nil, httpapi.DefaultDeviceIngressLimits())
	if e != nil {
		t.Fatal(e)
	}
	for range 2 {
		go func() { deviceRequest(g, "192.0.2.1"); done <- struct{}{} }()
	}
	<-entered
	<-entered
	w := deviceRequest(g, "192.0.2.1")
	if w.Code != 429 || w.Header().Get("Retry-After") != "1" {
		close(release)
		t.Fatal("per-IP concurrency bypassed")
	}
	close(release)
	<-done
	<-done
	// A subsequent request has an actual free permit, not optimistic UI state.
	if deviceRequest(g, "192.0.2.1").Code != 204 {
		t.Fatal("permit leaked after completion")
	}
}
func TestDeviceIngressNetworkRejectionDoesNotDrainSlowBody(t *testing.T) {
	l := httpapi.DefaultDeviceIngressLimits()
	l.RequestsPerIPMinute = 1
	url, client, _ := startDeviceServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.Copy(io.Discard, r.Body); w.WriteHeader(400) }), l, false)
	first, e := client.Post(url, "application/json", strings.NewReader("malformed"))
	if e != nil {
		t.Fatal(e)
	}
	_ = first.Body.Close()
	c, e := net.DialTimeout("tcp", strings.TrimPrefix(url, "http://"), time.Second)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(time.Second))
	_, _ = io.WriteString(c, "POST /fixture HTTP/1.1\r\nHost: fixture\r\nContent-Length: 1000000\r\n\r\nx")
	start := time.Now()
	resp, e := http.ReadResponse(bufio.NewReader(c), nil)
	if e != nil {
		t.Fatal("budget rejection stalled or disappeared")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 429 || time.Since(start) > 500*time.Millisecond {
		t.Fatal("rejected body was drained")
	}
}
func TestDeviceServerWriteDeadlineInterruptsNonReadingClient(t *testing.T) {
	l := shortDeviceLimits()
	l.ReadHeaderTimeout = 50 * time.Millisecond
	l.ReadTimeout = 100 * time.Millisecond
	l.RequestTimeout = 150 * time.Millisecond
	l.WriteTimeout = 200 * time.Millisecond
	finished := make(chan bool, 1)
	url, _, _ := startDeviceServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		chunk := make([]byte, 65536)
		for range 2048 {
			if _, e := w.Write(chunk); e != nil {
				finished <- true
				return
			}
		}
		finished <- false
	}), l, false)
	c, e := net.DialTimeout("tcp", strings.TrimPrefix(url, "http://"), time.Second)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = c.Close() }()
	if tcp, ok := c.(*net.TCPConn); ok {
		_ = tcp.SetReadBuffer(1024)
	}
	_, _ = io.WriteString(c, "GET /fixture HTTP/1.1\r\nHost: fixture\r\n\r\n")
	select {
	case bounded := <-finished:
		if !bounded {
			t.Fatal("fixture unexpectedly buffered complete response")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("actual socket write was not bounded")
	}
}
func TestDeviceServerConnectionStartBudgetAndQuotaWaitShutdown(t *testing.T) {
	l := httpapi.DefaultDeviceIngressLimits()
	l.Concurrent = 1
	l.ConcurrentPerIP = 1
	l.Connections = 1
	l.ConnectionsPerMinute = 1
	url, client, s := startDeviceServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Connection", "close")
		w.WriteHeader(204)
	}), l, false)
	resp, e := client.Get(url)
	if e != nil {
		t.Fatal(e)
	}
	_ = resp.Body.Close()
	c, e := net.DialTimeout("tcp", strings.TrimPrefix(url, "http://"), time.Second)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(time.Second))
	_, _ = io.WriteString(c, "GET / HTTP/1.1\r\nHost: fixture\r\n\r\n")
	var b [1]byte
	if _, e = c.Read(b[:]); e == nil {
		t.Fatal("connection-start budget bypassed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if s.Shutdown(ctx) != nil {
		t.Fatal("minute-quota wait blocked shutdown")
	}
}
