//go:build windows

package managed

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

// Synthetic trusted TLS peer; native original DPAPI/files/SQLite remain real.
// Server clock advances synthetically; host clock and real ERP are untouched.
type observationPeer struct {
	heartbeatCapabilities        string
	mu                           sync.Mutex
	auth, heartbeats, gets       int
	lastHeartbeat                agentcontrol.Heartbeat
	configInterval, beatInterval *int
	configIntervalOnce           bool
	deny, near, lost             bool
	rawLost                      string
	reserves, uploads            int
	raw                          rawprotocol.Status
	public                       ed25519.PublicKey
	identity                     rawprotocol.Identity
	at, expiry                   time.Time
}

func sessionFixture(t *testing.T) (*Store, *ObservationSession, *observationPeer) {
	t.Helper()
	p := &observationPeer{at: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)}
	challenge := uuid.New()
	nonce := bytes.Repeat([]byte{3}, 32)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if p.heartbeatCapabilities != "" {
			w.Header().Set(agentcontrol.ConfigCapabilitiesHeader, p.heartbeatCapabilities)
		}
		switch r.URL.Path {
		case "/v1/devices/challenge":
			_ = json.NewEncoder(w).Encode(map[string]any{"challenge_id": challenge, "nonce": base64.RawURLEncoding.EncodeToString(nonce), "expires_at": p.at.Add(time.Minute)})
		case "/v1/devices/token":
			var in map[string]string
			_ = json.NewDecoder(r.Body).Decode(&in)
			sig, _ := base64.RawURLEncoding.DecodeString(in["signature"])
			if !ed25519.Verify(p.public, deviceproof.ChallengeMessage(p.identity.DeviceID, challenge, nonce), sig) {
				t.Error("replacement key used")
				w.WriteHeader(400)
				return
			}
			p.auth++
			p.expiry = p.at.Add(15 * time.Minute)
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": fmt.Sprintf("synthetic-token-%d", p.auth), "token_type": "Bearer", "expires_at": p.expiry})
		case "/v1/devices/config":
			p.gets++
			if p.deny {
				p.deny = false
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(401)
				_, _ = w.Write([]byte(`{"type":"denied","title":"denied","status":401}`))
				return
			}
			c := agentcontrol.Config{Schema: 1, Identity: p.identity, ServerTime: p.at, SessionExpires: p.expiry, HeartbeatInterval: 60, Commands: []string{}, HotInterval: p.configInterval}
			c.Version = c.Digest()
			_ = json.NewEncoder(w).Encode(c)
			if p.configIntervalOnce {
				p.configInterval = nil
				p.configIntervalOnce = false
			}
		case "/v1/devices/heartbeat":
			body, e := io.ReadAll(io.LimitReader(r.Body, 4097))
			if e != nil {
				t.Error(e)
				w.WriteHeader(400)
				return
			}
			p.lastHeartbeat, e = agentcontrol.DecodeHeartbeat(body)
			if e != nil {
				t.Error(e)
				w.WriteHeader(400)
				return
			}
			p.heartbeats++
			if p.lost {
				conn, _, e := w.(http.Hijacker).Hijack()
				if e == nil {
					_ = conn.Close()
				}
				return
			}
			c := agentcontrol.Config{Schema: 1, Identity: p.identity, ServerTime: p.at, SessionExpires: p.expiry, HeartbeatInterval: 60, Commands: []string{}, HotInterval: p.beatInterval}
			c.Version = c.Digest()
			_ = json.NewEncoder(w).Encode(c)
			if p.near {
				p.at = p.expiry.Add(-90 * time.Second)
				p.near = false
			} else {
				p.at = p.at.Add(time.Minute)
			}
		case "/v1/batches":
			p.reserves++
			if r.Header.Get("Authorization") != fmt.Sprintf("Bearer synthetic-token-%d", p.auth) {
				t.Error("queue did not share latest memory session")
			}
			announcement, e := batchmeta.Decode(r.Body)
			if e != nil {
				t.Error(e)
				w.WriteHeader(400)
				return
			}
			request, _ := uuid.Parse(r.Header.Get("Idempotency-Key"))
			p.raw = rawprotocol.Status{Identity: p.identity, RequestID: request, BatchID: uuid.New(), State: "reserved", Announcement: announcement, RawOnly: true}
			if p.rawLost == "reserve" {
				conn, _, e := w.(http.Hijacker).Hijack()
				if e == nil {
					_ = conn.Close()
				}
				return
			}
			w.WriteHeader(201)
			_ = json.NewEncoder(w).Encode(p.raw)
		default:
			if r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/v1/batches/") {
				p.uploads++
				body, e := io.ReadAll(r.Body)
				sum := sha256.Sum256(body)
				if e != nil || int64(len(body)) != p.raw.Announcement.Size || hex.EncodeToString(sum[:]) != p.raw.Announcement.SHA256 {
					t.Error("changed sealed bytes")
				}
				p.raw.State = "raw_received"
				p.raw.RawVerified = true
				if p.rawLost == "upload" {
					conn, _, e := w.(http.Hijacker).Hijack()
					if e == nil {
						_ = conn.Close()
					}
					return
				}
				_ = json.NewEncoder(w).Encode(p.raw)
				return
			}
			t.Error("unexpected request/enrollment")
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(server.Close)
	profile, e := ReadProfile(strings.NewReader(profileJSON))
	if e != nil {
		t.Fatal(e)
	}
	profile.Origin = server.URL
	store, e := Create(context.Background(), filepath.Join(t.TempDir(), "managed"), profile, []byte("synthetic-original-password"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = store.Close() })
	key, pw, e := store.secrets()
	clear(pw)
	if e != nil {
		t.Fatal(e)
	}
	p.public = bytes.Clone(key.Public().(ed25519.PublicKey))
	clear(key)
	p.identity = rawprotocol.Identity{DeviceID: uuid.New(), TenantID: profile.ExpectedTenantID, StoreID: profile.ExpectedStoreID}
	if store.phase(context.Background(), "initialized", "pair_attempted", rawprotocol.Identity{}) != nil || store.phase(context.Background(), "pair_attempted", "paired", p.identity) != nil {
		t.Fatal("fixture binding")
	}
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	session, e := store.NewObservations(context.Background(), roots)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(session.Close)
	return store, session, p
}
func TestNativeTelemetryKnownResourcesUnknownERPNoStateMutation(t *testing.T) {
	store, session, peer := sessionFixture(t)
	path := filepath.Join(store.root, "spool", "state.db")
	before, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	h := agentcontrol.Heartbeat{Schema: 2, AgentVersion: "dev", Arch: "386", Telemetry: &agentcontrol.Telemetry{}}
	if _, e = session.Observe(context.Background(), h); e != nil {
		t.Fatal(e)
	}
	peer.mu.Lock()
	sample := peer.lastHeartbeat.Telemetry
	peer.mu.Unlock()
	if sample == nil || sample.WindowsVersion == nil || sample.Disk == nil || sample.Spool == nil || sample.Spool.TotalBytes <= 0 || sample.Spool.Lots != 0 || sample.DBReachable != nil || sample.ERPVersion != nil || sample.UpdaterVersion != nil || sample.ConnectorVersion != nil || sample.Streams != nil {
		t.Fatal("fabricated/unavailable native telemetry", sample)
	}
	after, e := os.ReadFile(path)
	if e != nil || !bytes.Equal(before, after) {
		t.Fatal("resource sampling mutated original SQLite")
	}
	// Missing spool is unknown, NOT zero nor a reason to invent healthy source.
	if e = os.Rename(filepath.Join(store.root, "spool"), filepath.Join(store.root, "spool-preserved")); e != nil {
		t.Fatal(e)
	}
	if _, e = session.Observe(context.Background(), h); e != nil {
		t.Fatal(e)
	}
	peer.mu.Lock()
	defer peer.mu.Unlock()
	if peer.lastHeartbeat.Telemetry.Spool != nil {
		t.Fatal("missing spool converted to zero")
	}
}
func TestObservationMemoryReuseAndServerDurationRenewal(t *testing.T) {
	for _, mode := range []string{"reuse", "near", "denied-get"} {
		t.Run(mode, func(t *testing.T) {
			_, session, peer := sessionFixture(t)
			h := agentcontrol.Heartbeat{Schema: 1, AgentVersion: "dev", Arch: "amd64"}
			if mode == "near" {
				peer.near = true
			}
			if _, e := session.Observe(context.Background(), h); e != nil {
				t.Fatal(e)
			}
			peer.mu.Lock()
			peer.deny = mode == "denied-get"
			peer.mu.Unlock()
			if _, e := session.Observe(context.Background(), h); e != nil {
				t.Fatal(e)
			}
			peer.mu.Lock()
			defer peer.mu.Unlock()
			want := 1
			if mode != "reuse" {
				want = 2
			}
			if peer.auth != want || peer.heartbeats != 2 {
				t.Fatal("session churn or POST replay", peer.auth, peer.heartbeats)
			}
		})
	}
}
func TestObservationPeriodicWorkerStopsWithoutReplayingLostWrite(t *testing.T) {
	_, session, peer := sessionFixture(t)
	peer.lost = true
	if e := session.Run(context.Background(), agentcontrol.Heartbeat{Schema: 1, AgentVersion: "dev", Arch: "386"}, nil); e == nil {
		t.Fatal("lost heartbeat accepted")
	}
	peer.mu.Lock()
	defer peer.mu.Unlock()
	if peer.auth != 1 || peer.heartbeats != 1 {
		t.Fatal("lost write refreshed/replayed")
	}
}
func TestObservationCachedTokenDoesNotHideMissingOriginalCustody(t *testing.T) {
	store, session, peer := sessionFixture(t)
	h := agentcontrol.Heartbeat{Schema: 1, AgentVersion: "dev", Arch: "386"}
	if _, e := session.Observe(context.Background(), h); e != nil {
		t.Fatal(e)
	}
	if e := os.Rename(filepath.Join(store.root, "secrets.bin"), filepath.Join(store.root, "secrets.original")); e != nil {
		t.Fatal(e)
	}
	if _, e := session.Observe(context.Background(), h); e == nil {
		t.Fatal("cached bearer concealed missing original ciphertext")
	}
	peer.mu.Lock()
	defer peer.mu.Unlock()
	if peer.auth != 1 || peer.heartbeats != 1 {
		t.Fatal("missing custody caused network/fallback")
	}
}
func TestPresenceAndPreparedQueueShareSessionAndNeverReplayWrites(t *testing.T) {
	for _, lost := range []string{"none", "reserve", "upload"} {
		t.Run(lost, func(t *testing.T) {
			ctx := context.Background()
			store, session, peer := sessionFixture(t)
			local, e := spool.Open(ctx, filepath.Join(store.root, "spool"), store.config.Source.SourceStore)
			if e != nil {
				t.Fatal(e)
			}
			lot, e := local.Begin(ctx, "2026-04-01")
			if e != nil {
				t.Fatal(e)
			}
			sealed, e := lot.Seal(ctx)
			if e != nil {
				t.Fatal(e)
			}
			if e = local.Close(); e != nil {
				t.Fatal(e)
			}
			if _, e = store.Transfer(ctx, sealed.ID, "prepare", "hot", "synthetic-local-v1", session.roots); e != nil {
				t.Fatal(e)
			}
			h := agentcontrol.Heartbeat{Schema: 1, AgentVersion: "dev", Arch: "386"}
			if _, e = session.Observe(ctx, h); e != nil {
				t.Fatal(e)
			}
			peer.mu.Lock()
			peer.rawLost = lost
			peer.mu.Unlock()
			e = session.QueueOnce(ctx)
			if (lost == "none") != (e == nil) {
				t.Fatal("raw confirmation mismatch", e)
			}
			// Explicit second pass is a read-only validation: completed work stays put;
			// uncertain reserve/upload intent refuses without another POST/PUT.
			e = session.QueueOnce(ctx)
			if (lost == "none") != (e == nil) {
				t.Fatal("unsafe second pass", e)
			}
			if _, e = session.Observe(ctx, h); e != nil {
				t.Fatal(e)
			}
			peer.mu.Lock()
			defer peer.mu.Unlock()
			wantUploads := 1
			if lost == "reserve" {
				wantUploads = 0
			}
			if peer.auth != 1 || peer.reserves != 1 || peer.uploads != wantUploads || peer.heartbeats != 2 {
				t.Fatal("token churn/replay", peer.auth, peer.reserves, peer.uploads, peer.heartbeats)
			}
		})
	}
}
func TestObservationWorkerCancellationAndOriginalLifecycle(t *testing.T) {
	store, session, peer := sessionFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	e := session.Run(ctx, agentcontrol.Heartbeat{Schema: 1, AgentVersion: "dev", Arch: "386"}, func(agentcontrol.Config) error { cancel(); return nil })
	if !errors.Is(e, context.Canceled) {
		t.Fatal("worker stop not acknowledged", e)
	}
	session.Close()
	if _, e = session.Observe(context.Background(), agentcontrol.Heartbeat{Schema: 1, AgentVersion: "dev", Arch: "386"}); e == nil {
		t.Fatal("closed session reopened")
	}
	peer.mu.Lock()
	if peer.auth != 1 || peer.heartbeats != 1 {
		t.Error("worker repeated observation")
	}
	peer.mu.Unlock()
	if e = store.Close(); e != nil {
		t.Fatal(e)
	}
}
