package httpapi_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/httpapi"
)

type deviceWriter struct {
	*httptest.ResponseRecorder
	read, write time.Time
	fail        bool
}

func (w *deviceWriter) SetReadDeadline(t time.Time) error {
	w.read = t
	if w.fail {
		return errors.New("secret-marker")
	}
	return nil
}
func (w *deviceWriter) SetWriteDeadline(t time.Time) error { w.write = t; return nil }
func deviceRequest(g http.Handler, ip string) *deviceWriter {
	w := &deviceWriter{ResponseRecorder: httptest.NewRecorder()}
	r := httptest.NewRequest("POST", "https://example.invalid/v1/devices/pair", strings.NewReader("malformed"))
	r.RemoteAddr = ip + ":1234"
	r.Header.Set("X-Forwarded-For", "203.0.113.99")
	g.ServeHTTP(w, r)
	return w
}
func TestDeviceIngressChargesMalformedTrafficBeforeDispatch(t *testing.T) {
	limits := httpapi.DefaultDeviceIngressLimits()
	limits.RequestsPerMinute = 3
	limits.RequestsPerIPMinute = 3
	var calls atomic.Int32
	g, e := httpapi.NewDeviceIngress(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1); w.WriteHeader(400) }), nil, limits)
	if e != nil {
		t.Fatal(e)
	}
	for range 3 {
		w := deviceRequest(g, "192.0.2.1")
		if w.Code != 400 || w.read.IsZero() || w.write.IsZero() {
			t.Fatal("admitted request missing deadline")
		}
	}
	w := deviceRequest(g, "192.0.2.2")
	if w.Code != 429 || calls.Load() != 3 || w.Header().Get("Retry-After") != "60" || w.Header().Get("Cache-Control") != "no-store" || len(w.Result().Cookies()) != 0 {
		t.Fatal("global pre-parse budget bypassed")
	}
	limits = httpapi.DefaultDeviceIngressLimits()
	limits.RequestsPerIPMinute = 1
	g, e = httpapi.NewDeviceIngress(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(400) }), nil, limits)
	if e != nil {
		t.Fatal(e)
	}
	if deviceRequest(g, "192.0.2.1").Code != 400 || deviceRequest(g, "192.0.2.1").Code != 429 {
		t.Fatal("untrusted forwarded header bypassed IP budget")
	}
}
func TestDeviceIngressRefusesUnsafeLimitsAndUnsupportedDeadlines(t *testing.T) {
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("unsafe dispatch") })
	limits := httpapi.DefaultDeviceIngressLimits()
	if _, e := httpapi.NewDeviceIngress(nil, nil, limits); e == nil {
		t.Fatal("nil backend accepted")
	}
	if _, e := httpapi.NewDeviceIngress(next, []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")}, limits); e == nil {
		t.Fatal("trust-all accepted")
	}
	bad := limits
	bad.Concurrent = 0
	if _, e := httpapi.NewDeviceIngress(next, nil, bad); e == nil {
		t.Fatal("unbounded concurrency")
	}
	bad = limits
	bad.RequestTimeout = bad.WriteTimeout + time.Second
	if _, e := httpapi.NewDeviceIngress(next, nil, bad); e == nil {
		t.Fatal("incoherent deadline")
	}
	g, e := httpapi.NewDeviceIngress(next, nil, limits)
	if e != nil {
		t.Fatal(e)
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "https://example.invalid/v1/devices/pair", nil)
	r.RemoteAddr = "192.0.2.1:1234"
	g.ServeHTTP(w, r)
	if w.Code != 503 {
		t.Fatal("silently ignored missing I/O deadlines")
	}
}
