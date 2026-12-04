//go:build windows

package main

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/managed"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
	"golang.org/x/sys/windows/svc"
)

type scmPeer struct {
	mu          sync.Mutex
	mode        string
	auth, beats int
	blocked     chan struct{}
	public      ed25519.PublicKey
	identity    rawprotocol.Identity
	queueReads  chan time.Time
	configReads int
}

func serviceFixture(t *testing.T, paired bool) (string, *x509.CertPool, *scmPeer) {
	t.Helper()
	peer := &scmPeer{identity: rawprotocol.Identity{DeviceID: uuid.New(), TenantID: uuid.MustParse("22222222-2222-4222-8222-222222222222"), StoreID: uuid.MustParse("33333333-3333-4333-8333-333333333333")}}
	nonce := make([]byte, 32)
	nonce[0] = 1
	challenge := uuid.New()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer.mu.Lock()
		defer peer.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		switch r.URL.Path {
		case "/v1/devices/pair":
			var in map[string]string
			_ = json.NewDecoder(r.Body).Decode(&in)
			public, _ := base64.RawURLEncoding.DecodeString(in["public_key"])
			sig, _ := base64.RawURLEncoding.DecodeString(in["signature"])
			if len(public) != 32 || !ed25519.Verify(public, deviceproof.PairMessage(in["code"], public), sig) {
				t.Error("pair proof")
				w.WriteHeader(400)
				return
			}
			peer.public = public
			w.WriteHeader(201)
			_ = json.NewEncoder(w).Encode(peer.identity)
		case "/v1/devices/challenge":
			_ = json.NewEncoder(w).Encode(map[string]any{"challenge_id": challenge, "nonce": base64.RawURLEncoding.EncodeToString(nonce), "expires_at": time.Now().UTC().Add(time.Minute)})
		case "/v1/devices/token":
			var in map[string]string
			_ = json.NewDecoder(r.Body).Decode(&in)
			sig, _ := base64.RawURLEncoding.DecodeString(in["signature"])
			if !ed25519.Verify(peer.public, deviceproof.ChallengeMessage(peer.identity.DeviceID, challenge, nonce), sig) {
				t.Error("not original service key")
				w.WriteHeader(400)
				return
			}
			peer.auth++
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "synthetic-service-token", "token_type": "Bearer", "expires_at": time.Now().UTC().Add(15 * time.Minute)})
		case "/v1/devices/config", "/v1/devices/heartbeat":
			if r.Header.Get("Authorization") != "Bearer synthetic-service-token" {
				t.Error("missing bearer")
				w.WriteHeader(401)
				return
			}
			if peer.mode == "block-queue" && peer.beats == 1 && r.URL.Path == "/v1/devices/config" {
				close(peer.blocked)
				<-r.Context().Done()
				return
			}
			if peer.mode == "limited" {
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(429)
				_, _ = w.Write([]byte(`{"type":"limited","title":"limited","status":429}`))
				return
			}
			if peer.mode == "denied" {
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(401)
				_, _ = w.Write([]byte(`{"type":"denied","title":"denied","status":401}`))
				return
			}
			if r.URL.Path == "/v1/devices/heartbeat" {
				peer.beats++
				body, readErr := io.ReadAll(io.LimitReader(r.Body, 4097))
				if _, e := agentcontrol.DecodeHeartbeat(body); e != nil || readErr != nil {
					t.Error("unsafe heartbeat", e)
					w.WriteHeader(400)
					return
				}
				if peer.mode == "lost" {
					conn, _, e := w.(http.Hijacker).Hijack()
					if e == nil {
						_ = conn.Close()
					}
					return
				}
			}
			now := time.Now().UTC()
			c := agentcontrol.Config{Schema: 1, Identity: peer.identity, ServerTime: now, SessionExpires: now.Add(14 * time.Minute), HeartbeatInterval: 60, Commands: []string{}}
			if peer.mode == "interval" && r.URL.Path == "/v1/devices/config" {
				peer.configReads++
				// Initial presence config keeps the installed 60s. The immediate
				// queue sees 10s, then the next queue sees a change to 11s.
				if peer.configReads >= 2 {
					seconds := 10
					if peer.configReads >= 3 {
						seconds = 11
					}
					c.HotInterval = &seconds
					peer.queueReads <- time.Now()
				}
			}
			if peer.mode == "foreign" {
				c.StoreID = uuid.New()
			}
			c.Version = c.Digest()
			_ = json.NewEncoder(w).Encode(c)
		default:
			t.Error("unexpected service network/source operation", r.URL.Path)
			w.WriteHeader(400)
		}
	}))
	t.Cleanup(server.Close)
	profile, e := managed.ReadProfile(strings.NewReader(`{"expected_tenant_id":"22222222-2222-4222-8222-222222222222","expected_store_id":"33333333-3333-4333-8333-333333333333","origin":"https://example.invalid","source":{"host":"127.0.0.1","port":3306,"database":"gerente","user":"crmf_fixture","source_store":101,"timezone":"America/Sao_Paulo"},"interval_seconds":60}`))
	if e != nil {
		t.Fatal(e)
	}
	profile.Origin = server.URL
	root := filepath.Join(t.TempDir(), "managed")
	store, e := managed.Create(context.Background(), root, profile, []byte("synthetic-only-password"))
	if e != nil {
		t.Fatal(e)
	}
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	if paired {
		if _, e = store.Pair(context.Background(), "ABCDEFGH", roots); e != nil {
			_ = store.Close()
			t.Fatal(e)
		}
	}
	if e = store.Close(); e != nil {
		t.Fatal(e)
	}
	return root, roots, peer
}
func TestSCMStopCancelsActiveOperationalQueueRead(t *testing.T) {
	root, roots, peer := serviceFixture(t, true)
	peer.mu.Lock()
	peer.mode = "block-queue"
	peer.blocked = make(chan struct{})
	blocked := peer.blocked
	peer.mu.Unlock()
	requests := make(chan svc.ChangeRequest, 1)
	updates := make(chan svc.Status, 8)
	done := make(chan uint32, 1)
	finished := make(chan struct{})
	// Registered after serviceFixture: quiesce the service before TempDir and
	// the TLS peer are cleaned up, including when a readiness assertion fails.
	t.Cleanup(func() {
		close(requests)
		select {
		case <-finished:
		case <-time.After(60 * time.Second):
			t.Error("service did not finish before fixture cleanup")
		}
	})
	go func() {
		defer close(finished)
		_, code := (&queueService{root: root, roots: roots}).Execute(nil, requests, updates)
		done <- code
	}()
	select {
	case <-blocked:
	case code := <-done:
		t.Fatal("service exited before queue config", code)
	// Startup permits 30s to open managed state and 25s for initial presence.
	// Do not confuse a loaded host with the cancellation bound checked below.
	case <-time.After(60 * time.Second):
		t.Fatal("queue config not reached")
	}
	requests <- svc.ChangeRequest{Cmd: svc.Stop}
	select {
	case code := <-done:
		if code != 0 {
			t.Fatal("unclean cancellation", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("SCM stop did not quiesce active HTTP")
	}
	reopened, e := managed.Open(context.Background(), root)
	if e != nil {
		t.Fatal("original lease not released", e)
	}
	_ = reopened.Close()
	peer.mu.Lock()
	defer peer.mu.Unlock()
	if peer.auth != 1 || peer.beats != 1 {
		t.Fatal("stop caused auth/heartbeat replay")
	}
}
func TestSCMOperationalReadinessRefusesForeignDeniedOrLostWithoutReplay(t *testing.T) {
	for _, mode := range []string{"foreign", "denied", "lost"} {
		t.Run(mode, func(t *testing.T) {
			root, roots, peer := serviceFixture(t, true)
			peer.mu.Lock()
			peer.mode = mode
			peer.mu.Unlock()
			updates := make(chan svc.Status, 8)
			specific, code := (&queueService{root: root, roots: roots}).Execute(nil, make(chan svc.ChangeRequest), updates)
			if !specific || code == 0 {
				t.Fatal("unconfirmed startup accepted")
			}
			close(updates)
			for u := range updates {
				if u.State == svc.Running {
					t.Fatal("running without initial authenticated heartbeat")
				}
			}
			peer.mu.Lock()
			defer peer.mu.Unlock()
			if peer.auth != 1 || peer.beats > 1 {
				t.Fatal("auth/write replay", peer.auth, peer.beats)
			}
		})
	}
}
