package httpapi_test

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/httpapi"
)

func TestDeviceServerBoundsIncompleteTLSHandshake(t *testing.T) {
	url, _, _ := startDeviceServer(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("incomplete TLS reached handler") }), shortDeviceLimits(), true)
	c, e := net.DialTimeout("tcp", strings.TrimPrefix(url, "https://"), time.Second)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(2 * time.Second))
	start := time.Now()
	_, _ = c.Write([]byte{0x16, 0x03, 0x01})
	var b [1]byte
	if _, e = c.Read(b[:]); e == nil || time.Since(start) > time.Second {
		t.Fatal("TLS handshake not bounded")
	}
}
func TestDeviceServerIdleConnectionExpires(t *testing.T) {
	url, _, _ := startDeviceServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }), shortDeviceLimits(), false)
	c, e := net.DialTimeout("tcp", strings.TrimPrefix(url, "http://"), time.Second)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(2 * time.Second))
	_, _ = io.WriteString(c, "GET / HTTP/1.1\r\nHost: fixture\r\n\r\n")
	reader := bufio.NewReader(c)
	resp, e := http.ReadResponse(reader, nil)
	if e != nil {
		t.Fatal(e)
	}
	_ = resp.Body.Close()
	start := time.Now()
	if _, e = reader.ReadByte(); e == nil || time.Since(start) > time.Second {
		t.Fatal("idle connection not expired")
	}
}
func TestDeviceIngressCopiesProxyConfiguration(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
	g, e := httpapi.NewDeviceIngress(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("missing proxy chain dispatched") }), trusted, httpapi.DefaultDeviceIngressLimits())
	if e != nil {
		t.Fatal(e)
	}
	trusted[0] = netip.MustParsePrefix("192.0.2.0/24")
	w := &deviceWriter{ResponseRecorder: httptest.NewRecorder()}
	r := httptest.NewRequest("POST", "https://example.invalid/", nil)
	r.RemoteAddr = "127.0.0.1:1234"
	g.ServeHTTP(w, r)
	if w.Code != 400 {
		t.Fatal("proxy configuration aliased")
	}
}
