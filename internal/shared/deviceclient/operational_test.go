package deviceclient

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

// This package's internal tests cannot share helpers from deviceclient_test.
func tlsFixture(t *testing.T, handler http.HandlerFunc) (*httptest.Server, *x509.CertPool) {
	t.Helper()
	s := httptest.NewUnstartedServer(handler)
	s.EnableHTTP2 = true
	s.StartTLS()
	t.Cleanup(s.Close)
	roots := x509.NewCertPool()
	roots.AddCert(s.Certificate())
	return s, roots
}
func observationFixture() agentcontrol.Config {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	interval := 5400
	c := agentcontrol.Config{Schema: 1, Identity: rawprotocol.Identity{DeviceID: uuid.New(), TenantID: uuid.New(), StoreID: uuid.New()}, ServerTime: now, SessionExpires: now.Add(15 * time.Minute), HotInterval: &interval, HeartbeatInterval: 60, Commands: []string{}}
	c.Version = c.Digest()
	return c
}
func TestOperationalSeparateCapabilityBoundTLSAndNoHostClockAuthority(t *testing.T) {
	config := observationFixture()
	from, realtime := "2026-05-01", true
	config.HistoryFrom, config.Realtime = &from, &realtime
	config.Version = config.Digest()
	var gets, posts atomic.Int32
	s, roots := tlsFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(agentcontrol.ConfigCapabilitiesHeader) != agentcontrol.EffectivePolicyCapability || r.Header.Get("Authorization") != "Bearer synthetic-memory-token" || r.Header.Get("Cookie") != "" || r.URL.RawQuery != "" || r.ProtoMajor != 1 {
			t.Error("unsafe machine transport")
		}
		switch r.URL.Path {
		case "/v1/devices/config":
			gets.Add(1)
			if r.Method != "GET" || r.ContentLength != 0 || r.Header.Get("Content-Type") != "" {
				t.Error("config shape")
			}
		case "/v1/devices/heartbeat":
			posts.Add(1)
			if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" {
				t.Error("heartbeat shape")
			}
		default:
			t.Error("capability escaped")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(config)
	})
	c, e := NewOperational(Config{Origin: s.URL, RootCAs: roots}, config.Identity)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	got, e := c.Configuration(context.Background(), "synthetic-memory-token")
	if e != nil || got.Version != config.Version || got.CaptureAuthorized || got.HistoryFrom == nil || *got.HistoryFrom != from || got.Realtime == nil || !*got.Realtime {
		t.Fatal("config", e)
	}
	if _, e = c.Heartbeat(context.Background(), "synthetic-memory-token", agentcontrol.Heartbeat{Schema: 1, AgentVersion: "dev", Arch: "386"}); e != nil {
		t.Fatal(e)
	}
	if gets.Load() != 1 || posts.Load() != 1 {
		t.Fatal("unexpected request count")
	}
	c.Close()
	if _, e = c.Configuration(context.Background(), "synthetic-memory-token"); e == nil || gets.Load() != 1 {
		t.Fatal("closed client reused")
	}
}
func TestOperationalRefusesForeignCapabilitiesAndInvalidResponse(t *testing.T) {
	for _, mode := range []string{"identity", "capture", "cookie", "redirect", "denied", "limited", "bad-content"} {
		t.Run(mode, func(t *testing.T) {
			config := observationFixture()
			var calls atomic.Int32
			s, roots := tlsFixture(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Cache-Control", "no-store")
				switch mode {
				case "identity":
					config.DeviceID = uuid.New()
					config.Version = config.Digest()
				case "capture":
					config.CaptureAuthorized = true
				case "cookie":
					w.Header().Set("Set-Cookie", "not-allowed=1")
				case "redirect":
					http.Redirect(w, r, "https://other.invalid", http.StatusFound)
					return
				case "denied":
					w.Header().Set("Content-Type", "application/problem+json")
					w.WriteHeader(401)
					_, _ = w.Write([]byte(`{"type":"denied","title":"denied","status":401}`))
					return
				case "limited":
					w.Header().Set("Content-Type", "application/problem+json")
					w.WriteHeader(429)
					_, _ = w.Write([]byte(`{"type":"limited","title":"limited","status":429}`))
					return
				case "bad-content":
					w.Header().Set("Content-Type", "text/plain")
				}
				_ = json.NewEncoder(w).Encode(config)
			})
			identity := config.Identity
			c, e := NewOperational(Config{Origin: s.URL, RootCAs: roots}, identity)
			if e != nil {
				t.Fatal(e)
			}
			defer c.Close()
			_, e = c.Configuration(context.Background(), "synthetic-token")
			if e == nil || calls.Load() != 1 {
				t.Fatal("unsafe response/retry")
			}
			if mode == "denied" && !errors.Is(e, ErrOperationalDenied) || mode == "limited" && !errors.Is(e, ErrOperationalLimited) {
				t.Fatal("lost refusal class", e)
			}
		})
	}
}
func TestOperationalLostHeartbeatNeverReplays(t *testing.T) {
	config := observationFixture()
	var posts atomic.Int32
	s, roots := tlsFixture(t, func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		conn, _, e := w.(http.Hijacker).Hijack()
		if e == nil {
			_ = conn.Close()
		}
	})
	c, e := NewOperational(Config{Origin: s.URL, RootCAs: roots}, config.Identity)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	_, e = c.Heartbeat(context.Background(), "synthetic-token", agentcontrol.Heartbeat{Schema: 1, AgentVersion: "1.0.0", Arch: "amd64"})
	if e == nil || posts.Load() != 1 {
		t.Fatal("lost observation repeated")
	}
}
func TestOperationalTLSAndInvalidInputRefuseBeforeRequest(t *testing.T) {
	config := observationFixture()
	var calls atomic.Int32
	s, _ := tlsFixture(t, func(http.ResponseWriter, *http.Request) { calls.Add(1) })
	c, e := NewOperational(Config{Origin: s.URL}, config.Identity)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	if _, e = c.Configuration(context.Background(), "synthetic-token"); e == nil || calls.Load() != 0 {
		t.Fatal("untrusted TLS")
	}
	if _, e = c.Heartbeat(context.Background(), "synthetic-token", agentcontrol.Heartbeat{Schema: 1, AgentVersion: "SECRET RAW ERROR", Arch: "386"}); e == nil || calls.Load() != 0 {
		t.Fatal("unsafe metadata sent")
	}
	if _, e = c.Configuration(context.Background(), "token\nheader"); e == nil || calls.Load() != 0 {
		t.Fatal("unsafe bearer")
	}
}
