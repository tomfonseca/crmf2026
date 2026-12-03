//go:build windows

package managed

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	candidate "github.com/crmf/crmf/connectors/linxbig/sold-subset/v1"
	"github.com/crmf/crmf/internal/agent/deltasync"
	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/agent/transfer"
	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/linxbig/soldcore"
	"github.com/crmf/crmf/internal/linxbig/soldmap"
	"github.com/crmf/crmf/internal/salesbatch"
	"github.com/crmf/crmf/internal/server/salesingest"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/google/uuid"
	"github.com/parquet-go/parquet-go"
)

// The Linux/PostgreSQL harness is --network none and cannot reach the Windows
// MariaDB loopback fixture. This faithful TLS peer uses the real Decode/mapper/
// Summarize pipeline plus an atomic key+bytes ledger and movement-key upserts.
// PostgreSQL persistence is separately exercised by sales-ingestion.sh.
func TestContinuousMariaDBToInlineTLS(t *testing.T) {
	c, pw, admin := continuousMariaDBFixture(t)
	defer clear(pw)
	clock, e := source.ProbeClock(t.Context(), c, pw)
	if e != nil {
		t.Fatal(e)
	}
	day := clock.LocalDate
	metadata, e := candidate.Metadata()
	if e != nil {
		t.Fatal(e)
	}
	mapper, e := soldmap.New(4, c.Timezone, metadata)
	if e != nil {
		t.Fatal(e)
	}
	names := make([]string, len(metadata.Columns))
	for i, col := range metadata.Columns {
		names[i] = col.Name
	}
	var mu sync.Mutex
	var config agentcontrol.Config
	var public ed25519.PublicKey
	challenge := uuid.New()
	nonce := bytes.Repeat([]byte{7}, 32)
	type accepted struct {
		announcement batchmeta.Announcement
		body         []byte
		receipt      rawprotocol.Processing
	}
	ledger := map[uuid.UUID]accepted{}
	rawFacts := map[string]rawsales.Row{}
	writes := map[string]int{}
	var summary salesbatch.Summary
	lost := false
	requests := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		switch r.URL.Path {
		case "/v1/devices/challenge":
			_ = json.NewEncoder(w).Encode(map[string]any{"challenge_id": challenge, "nonce": base64.RawURLEncoding.EncodeToString(nonce), "expires_at": time.Now().UTC().Add(time.Minute)})
		case "/v1/devices/token":
			var proof map[string]string
			_ = json.NewDecoder(r.Body).Decode(&proof)
			sig, _ := base64.RawURLEncoding.DecodeString(proof["signature"])
			if !ed25519.Verify(public, deviceproof.ChallengeMessage(config.DeviceID, challenge, nonce), sig) {
				t.Error("original key proof invalid")
				w.WriteHeader(400)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "synthetic-continuous-token", "token_type": "Bearer", "expires_at": time.Now().UTC().Add(15 * time.Minute)})
		case "/v1/devices/config", "/v1/devices/heartbeat":
			caps := agentcontrol.ParseConfigCapabilities(r.Header.Values(agentcontrol.ConfigCapabilitiesHeader))
			if !caps.DeltaSync || !caps.EffectivePolicy {
				t.Error("service did not negotiate delta capability")
			}
			config.ServerTime = time.Now().UTC()
			config.SessionExpires = config.ServerTime.Add(15 * time.Minute)
			config.Version = config.Digest()
			_ = json.NewEncoder(w).Encode(config)
		case "/v1/batches/inline":
			requests++
			if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer synthetic-continuous-token" || r.Header.Get("Content-Type") != "application/octet-stream" {
				t.Error("invalid inline transport")
				w.WriteHeader(400)
				return
			}
			key, e := uuid.Parse(r.Header.Get("Idempotency-Key"))
			if e != nil {
				t.Error(e)
				w.WriteHeader(400)
				return
			}
			encoded, e := base64.RawURLEncoding.Strict().DecodeString(r.Header.Get("X-CRMF-Announcement"))
			if e != nil {
				t.Error(e)
				w.WriteHeader(400)
				return
			}
			a, e := batchmeta.Decode(bytes.NewReader(encoded))
			if e != nil {
				t.Error(e)
				w.WriteHeader(400)
				return
			}
			body, e := io.ReadAll(io.LimitReader(r.Body, deltasync.MaxInlineBytes+1))
			if e != nil || len(body) > deltasync.MaxInlineBytes {
				t.Error("body ceiling")
				w.WriteHeader(400)
				return
			}
			if old, ok := ledger[key]; ok {
				if old.announcement != a || !bytes.Equal(old.body, body) {
					w.WriteHeader(409)
					return
				}
				_ = json.NewEncoder(w).Encode(old.receipt)
				return
			}
			if _, e = salesingest.Decode(r.Context(), 4, a, body); e != nil {
				t.Error("real central decoder rejected batch", e)
				w.WriteHeader(400)
				return
			}
			rows, e := parquet.Read[rawsales.Row](bytes.NewReader(body), int64(len(body)))
			if e != nil {
				t.Error(e)
				w.WriteHeader(400)
				return
			}
			next := map[string]rawsales.Row{}
			for key, row := range rawFacts {
				next[key] = row
			}
			for _, row := range rows {
				next[*row.Movement] = row
			}
			var items []salesbatch.Item
			for _, row := range next {
				cells := row.Cells()
				mapped, e := mapper.MapValues(names, cells[:])
				if errors.Is(e, soldcore.ErrOutsideProfile) {
					continue
				}
				if e != nil {
					t.Error(e)
					w.WriteHeader(400)
					return
				}
				items = append(items, mapped.Item)
			}
			projected, e := salesbatch.Summarize(items)
			if e != nil {
				t.Error(e)
				w.WriteHeader(400)
				return
			}
			receipt := rawprotocol.Processing{Processed: true, Receipt: rawprotocol.Status{Identity: config.Identity, BatchID: uuid.New(), RequestID: key, State: "raw_received", Announcement: a, RawOnly: true, RawVerified: true}}
			// Atomic simulated central commit, BEFORE intentionally losing its ack.
			rawFacts, summary = next, projected
			for _, row := range rows {
				writes[*row.Movement]++
			}
			ledger[key] = accepted{a, bytes.Clone(body), receipt}
			if !lost {
				lost = true
				conn, _, e := http.NewResponseController(w).Hijack()
				if e == nil {
					_ = conn.Close()
				}
				return
			}
			_ = json.NewEncoder(w).Encode(receipt)
		default:
			t.Error("unexpected route", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	profile, e := ReadProfile(strings.NewReader(profileJSON))
	if e != nil {
		t.Fatal(e)
	}
	profile.Source = c
	profile.Origin = server.URL
	profile.IntervalSeconds = 60
	s, e := Create(t.Context(), filepath.Join(t.TempDir(), "managed"), profile, pw)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	key, password, e := s.secrets()
	clear(password)
	if e != nil {
		t.Fatal(e)
	}
	public = bytes.Clone(key.Public().(ed25519.PublicKey))
	clear(key)
	identity := rawprotocol.Identity{DeviceID: uuid.New(), TenantID: profile.ExpectedTenantID, StoreID: profile.ExpectedStoreID}
	if s.phase(t.Context(), "initialized", "pair_attempted", rawprotocol.Identity{}) != nil || s.phase(t.Context(), "pair_attempted", "paired", identity) != nil {
		t.Fatal("local binding")
	}
	interval, realtime, history := 60, false, deltasync.PreviousDay(day)
	config = agentcontrol.Config{Schema: 1, Identity: identity, ServerTime: time.Now().UTC(), SessionExpires: time.Now().UTC().Add(15 * time.Minute), HotInterval: &interval, HistoryFrom: &history, Realtime: &realtime, HeartbeatInterval: 60, Commands: []string{}}
	config.Version = config.Digest()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	observations, e := s.NewObservations(t.Context(), roots)
	if e != nil {
		t.Fatal(e)
	}
	defer observations.Close()
	cycle := func(label string) {
		t.Helper()
		start := time.Now()
		if e := observations.QueueOnce(t.Context()); e != nil {
			t.Fatal(label, e)
		}
		status, e := s.Status(t.Context())
		if e != nil || status.SyncBlocked != "" {
			t.Fatal(label, "store blocked", status.SyncBlocked, e)
		}
		t.Logf("cycle %s: %s", label, time.Since(start))
	}
	cycle("gate-off")
	if requests != 0 {
		t.Fatal("gate-off submitted batch")
	}
	var values []string
	for i := 1; i <= 2401; i++ {
		values = append(values, fmt.Sprintf("(4,%d,%d,'%s 10:00:00',1,10.00,10.00,2,'S','N','N',7)", i, i, day))
	}
	admin("INSERT INTO gerente.movment VALUES " + strings.Join(values, ",") + ";")
	mu.Lock()
	config.CaptureAuthorized = true
	mu.Unlock()
	// Interrupt at one batch and restart the service/Store, not just SQLite.
	// The next cycle must continue the suffix without replaying its first 1000 rows.
	local, e := spool.Open(t.Context(), filepath.Join(s.root, "spool"), 4)
	if e != nil {
		t.Fatal(e)
	}
	rawClient, e := deviceclient.NewRaw(s.deviceConfig(roots), identity)
	if e != nil {
		t.Fatal(e)
	}
	partial := deltasync.Runner{Local: local, Target: spool.TransferTarget{Origin: server.URL, Identity: identity}, Source: continuousSource{c, pw}, BatchLimit: 1}
	partial.Send = func(ctx context.Context, id string) (spool.InlineRecord, error) {
		return transfer.SendInline(ctx, local, id, rawClient, "synthetic-continuous-token")
	}
	start := time.Now()
	if e = partial.Run(t.Context(), true, time.Minute); e != nil {
		t.Fatal(e)
	}
	t.Logf("cycle partial-hour-cap1: %s", time.Since(start))
	state, e := local.SyncState(t.Context())
	if e != nil || state.Watermark != 1000 || state.Hours[day][10].Known || state.Pass == nil || state.Pass.ID != 1000 {
		t.Fatal("premature hourly confirmation", e)
	}
	if e = local.Close(); e != nil {
		t.Fatal(e)
	}
	rawClient.Close()
	root := s.root
	observations.Close()
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	s, e = Open(t.Context(), root)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	observations, e = s.NewObservations(t.Context(), roots)
	if e != nil {
		t.Fatal(e)
	}
	defer observations.Close()
	cycle("bootstrap-resume-2401")
	mu.Lock()
	prefixWrites := writes["1"]
	mu.Unlock()
	if prefixWrites != 1 {
		t.Fatal("service restart replayed confirmed prefix", prefixWrites)
	}
	assert := func(rows int, net string) {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		if summary.SoldRows != rows || len(summary.Stores) != 1 || summary.Stores[0].Net != net {
			t.Fatalf("facts/aggregate mismatch: rows=%d stores=%+v", summary.SoldRows, summary.Stores)
		}
	}
	assert(2401, "24010.0000")
	mu.Lock()
	before := len(ledger)
	mu.Unlock()
	cycle("unchanged")
	mu.Lock()
	after := len(ledger)
	mu.Unlock()
	if before != after {
		t.Fatal("unchanged state submitted batch")
	}
	admin(fmt.Sprintf("UPDATE gerente.movment SET cancelado='S' WHERE filial_id=4 AND movment_id=1; UPDATE gerente.movment SET valor_tot=5.00 WHERE filial_id=4 AND movment_id=2; INSERT INTO gerente.movment VALUES(4,2402,2402,'%s 11:00:00',1,10.00,10.00,2,'S','N','N',7);", day))
	cycle("insert-cancel-alter")
	assert(2401, "24005.0000")
	// A lower-than-watermark late ID is found by its changed hour, not ID delta.
	admin(fmt.Sprintf("INSERT INTO gerente.movment VALUES(4,2400+10,2410,'%s 12:00:00',1,10.00,10.00,2,'S','N','N',7);", day))
	cycle("new-high-id")
	assert(2402, "24015.0000")
	admin(fmt.Sprintf("INSERT INTO gerente.movment VALUES(4,2405,2405,'%s 13:00:00',1,10.00,10.00,2,'S','N','N',7);", day))
	cycle("late-low-id")
	assert(2403, "24025.0000")
	admin("REVOKE SELECT ON gerente.movment FROM 'crmf_test_reader'@'%';")
	mu.Lock()
	config.CaptureAuthorized = false
	requestCount := requests
	mu.Unlock()
	cycle("operator-disabled-after-sync")
	mu.Lock()
	if requests != requestCount {
		t.Error("disabled gate resumed inline queue")
	}
	mu.Unlock()
	mu.Lock()
	if requests <= len(ledger) {
		t.Error("lost acknowledgement did not reuse original key")
	}
	mu.Unlock()
}
