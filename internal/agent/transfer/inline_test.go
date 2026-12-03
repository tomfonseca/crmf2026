package transfer

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

func TestInlineDurableRetries(t *testing.T) {
	for _, scenario := range []string{"success", "lost", "transient", "conflict", "invalid", "exhausted", "tamper", "foreign"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := t.Context()
			root := filepath.Join(t.TempDir(), "spool")
			local, e := spool.Create(ctx, root, 4)
			if e != nil {
				t.Fatal(e)
			}
			defer func() { _ = local.Close() }()
			lot, e := local.Begin(ctx, "2026-04-01")
			if e != nil {
				t.Fatal(e)
			}
			receipt, e := lot.Seal(ctx)
			if e != nil {
				t.Fatal(e)
			}
			_, sealed, e := local.ReadReady(ctx, receipt.ID)
			if e != nil {
				t.Fatal(e)
			}
			identity := rawprotocol.Identity{DeviceID: uuid.New(), TenantID: uuid.New(), StoreID: uuid.New()}
			calls := 0
			commits := 0
			var conserved *rawprotocol.Processing
			var originalKey, originalHeader string
			batch := uuid.New()
			a := batchmeta.Announcement{Version: 2, Stream: "sales_items", Track: "hot", SHA256: receipt.SHA256, Size: receipt.Bytes, RowCount: receipt.Rows, WindowFrom: "2026-04-01", WindowTo: "2026-04-01", ConnectorVersion: "synthetic-1", Mode: "snapshot"}
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				body, _ := io.ReadAll(r.Body)
				header, _ := base64.RawURLEncoding.Strict().DecodeString(r.Header.Get("X-CRMF-Announcement"))
				canonical, _ := json.Marshal(a)
				if r.URL.Path != "/v1/batches/inline" || r.Method != "POST" || r.Header.Get("Content-Type") != "application/octet-stream" || r.Header.Get("Authorization") != "Bearer synthetic" || !bytes.Equal(body, sealed) || !bytes.Equal(header, canonical) {
					t.Error("inline contract violated")
				}
				if calls == 1 {
					originalKey = r.Header.Get("Idempotency-Key")
					originalHeader = r.Header.Get("X-CRMF-Announcement")
				}
				if originalKey != r.Header.Get("Idempotency-Key") || originalHeader != r.Header.Get("X-CRMF-Announcement") {
					t.Error("retry identity changed")
				}
				// Synthetic E08 ledger: key + announcement commits exactly once,
				// including BEFORE the connection is lost.
				if (scenario == "success" || scenario == "lost" || scenario == "transient") && conserved == nil {
					key, _ := uuid.Parse(originalKey)
					saved := rawprotocol.Processing{Processed: true, Receipt: rawprotocol.Status{Identity: identity, BatchID: batch, RequestID: key, State: "raw_received", RawVerified: true, RawOnly: true, Announcement: a}}
					conserved = &saved
					commits++
				}
				if scenario == "lost" && calls == 1 {
					conn, _, err := http.NewResponseController(w).Hijack()
					if err == nil {
						_ = conn.Close()
					}
					return
				}
				code := 200
				switch scenario {
				case "transient":
					if calls == 1 {
						code = 503
					}
					if calls == 2 {
						code = 429
					}
				case "conflict":
					code = 409
				case "invalid":
					code = 422
				case "exhausted":
					code = 500
				}
				w.Header().Set("Cache-Control", "no-store")
				if code != 200 {
					w.Header().Set("Content-Type", "application/problem+json")
					w.WriteHeader(code)
					_, _ = fmt.Fprintf(w, `{"type":"synthetic","title":"synthetic","status":%d}`, code)
					return
				}
				key, _ := uuid.Parse(originalKey)
				bound := identity
				if scenario == "foreign" {
					bound.DeviceID = uuid.New()
				}
				w.Header().Set("Content-Type", "application/json")
				if conserved != nil {
					_ = json.NewEncoder(w).Encode(*conserved)
					return
				}
				_ = json.NewEncoder(w).Encode(rawprotocol.Processing{Processed: true, Receipt: rawprotocol.Status{Identity: bound, BatchID: batch, RequestID: key, State: "raw_received", RawVerified: true, RawOnly: true, Announcement: a}})
			}))
			server.TLS = &tls.Config{MinVersion: tls.VersionTLS13}
			server.StartTLS()
			defer server.Close()
			roots := x509.NewCertPool()
			roots.AddCert(server.Certificate())
			client, e := deviceclient.NewRaw(deviceclient.Config{Origin: server.URL, RootCAs: roots}, identity)
			if e != nil {
				t.Fatal(e)
			}
			defer client.Close()
			prepared, e := PrepareInline(ctx, local, receipt.ID, client, a, 0)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = Send(ctx, local, receipt.ID, client, "synthetic"); e == nil {
				t.Fatal("legacy sender adopted inline intent")
			}
			// Crash/reopen after durable intent; no regenerated key or descriptor.
			if e = local.Close(); e != nil {
				t.Fatal(e)
			}
			local, e = spool.Open(ctx, root, 4)
			if e != nil {
				t.Fatal(e)
			}
			if scenario == "tamper" {
				if e = os.WriteFile(filepath.Join(root, receipt.ID+".parquet"), bytes.Repeat([]byte("x"), len(sealed)), 0600); e != nil {
					t.Fatal(e)
				}
			}
			waits := 0
			wait := func(_ context.Context, d time.Duration) error {
				waits++
				if d < 500*time.Millisecond || d > 30*time.Second {
					t.Error("unbounded backoff")
				}
				return nil
			}
			got, e := sendInline(ctx, local, receipt.ID, client, "synthetic", wait)
			success := scenario == "success" || scenario == "lost" || scenario == "transient"
			if success {
				if commits != 1 {
					t.Fatal("server duplicated processing", commits)
				}
				if e != nil || got.InlineState != "processed" || got.Processing.Receipt.BatchID != batch || got.RequestID != prepared.RequestID {
					t.Fatal("success receipt", got, e)
				}
				before := calls
				if _, e = SendInline(ctx, local, receipt.ID, client, "synthetic"); e != nil || calls != before {
					t.Fatal("success replayed", e)
				}
			} else if e == nil {
				t.Fatal("failure accepted")
			}
			want := 1
			switch scenario {
			case "lost":
				want = 2
			case "transient":
				want = 3
			case "exhausted":
				want = 5
			case "tamper":
				want = 0
			}
			if calls != want {
				t.Fatalf("calls=%d want=%d", calls, want)
			}
			if want > 0 && waits != want-1 {
				t.Fatal("backoff missing", waits)
			}
			if scenario != "tamper" {
				if e = local.Close(); e != nil {
					t.Fatal(e)
				}
				local, e = spool.Open(ctx, root, 4)
				if e != nil {
					t.Fatal(e)
				}
				report, e := local.Inspect(ctx)
				if e != nil || len(report.Inline) != 1 {
					t.Fatal("durability", e)
				}
				if !success && report.Inline[0].InlineState != "inspection" {
					t.Fatal("not marked for inspection")
				}
				before := calls
				_, _ = sendInline(ctx, local, receipt.ID, client, "synthetic", wait)
				if calls != before {
					t.Fatal("terminal transfer replayed")
				}
			}
		})
	}
}

func TestInlineBackoffCap(t *testing.T) {
	for i := 1; i <= 30; i++ {
		for j := 0; j < 20; j++ {
			d := inlineBackoff(i)
			if d < 500*time.Millisecond || d > 30*time.Second {
				t.Fatal(d)
			}
		}
	}
}
