package deviceclient_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

func rawIdentity() rawprotocol.Identity {
	return rawprotocol.Identity{DeviceID: uuid.New(), TenantID: uuid.New(), StoreID: uuid.New()}
}
func rawStatus(identity rawprotocol.Identity) rawprotocol.Status {
	return rawprotocol.Status{Identity: identity, BatchID: uuid.New(), RequestID: uuid.New(), State: "reserved", RawOnly: true, Announcement: batchmeta.Announcement{Version: 1, Stream: "sales_items", Track: "hot", Size: 1, SHA256: strings.Repeat("0", 64), WindowFrom: "2026-04-01", WindowTo: "2026-04-01", ConnectorVersion: "synthetic-1"}}
}
func TestRawClientBoundBearerTLSAndNoReplayAfterLostResponse(t *testing.T) {
	identity := rawIdentity()
	status := rawStatus(identity)
	var calls atomic.Int32
	s, roots := tlsFixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.TLS.Version != 0x0304 || r.ProtoMajor != 1 || r.Header.Get("Authorization") != "Bearer synthetic-token" || r.Header.Get("Cookie") != "" || r.Header.Get("Origin") != "" || r.Header.Get("Accept-Encoding") != "" {
			t.Error("raw transport trust violated")
		}
		if r.Method == "PUT" {
			if r.ContentLength != 8192 {
				t.Error("wrong sealed body length")
			}
			n, _ := io.Copy(io.Discard, r.Body)
			if n != 8192 {
				t.Error("body truncated")
			}
			conn, _, e := http.NewResponseController(w).Hijack()
			if e == nil {
				_ = conn.Close()
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.URL.Path == "/v1/batches" {
			w.WriteHeader(201)
		}
		_ = json.NewEncoder(w).Encode(status)
	})
	c, e := deviceclient.NewRaw(deviceclient.Config{Origin: s.URL, RootCAs: roots}, identity)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	got, e := c.Reserve(t.Context(), "synthetic-token", status.RequestID, status.Announcement)
	if e != nil || got != status {
		t.Fatal("raw TLS reserve", e)
	}
	if _, e = c.Upload(t.Context(), "synthetic-token", status.BatchID, []byte(strings.Repeat("x", 8192))); e != deviceclient.ErrUnavailable {
		t.Fatal("lost response not uncertain")
	}
	if calls.Load() != 2 {
		t.Fatal("write automatically replayed")
	}
	if _, e = c.Inspect(t.Context(), "synthetic-token\r\nCookie: stolen", status.BatchID); e != deviceclient.ErrUnavailable || calls.Load() != 2 {
		t.Fatal("header injection reached network")
	}
	if _, e = c.Inspect(t.Context(), "synthetic-token", uuid.Nil); e != deviceclient.ErrUnavailable || calls.Load() != 2 {
		t.Fatal("invalid ID reached network")
	}
	c.Close()
	if _, e = c.Inspect(t.Context(), "synthetic-token", status.BatchID); e != deviceclient.ErrUnavailable || calls.Load() != 2 {
		t.Fatal("closed raw client made request")
	}
}
func TestRawClientRejectsForeignIdentityAndUntrustedResponseTransport(t *testing.T) {
	identity := rawIdentity()
	valid := rawStatus(identity)
	b, _ := json.Marshal(valid)
	for n, tc := range []struct {
		status  int
		body    string
		headers map[string]string
	}{
		{200, string(b), nil}, // inspect expects 200; valid shape but foreign identity below.
		{307, "", map[string]string{"Location": "https://example.invalid/capture"}},
		{200, string(b), map[string]string{"Set-Cookie": "bad=1"}},
		{200, string(b), map[string]string{"Content-Encoding": "gzip"}},
		{200, string(b), map[string]string{"Cache-Control": ""}},
		{200, strings.Replace(string(b), `"deletion_authorized":false`, `"deletion_authorized":true`, 1), nil},
		{200, string(b) + "{}", nil},
		{200, strings.Repeat("x", 8193), nil},
		{429, `{"type":"urn:synthetic","title":"limited","status":429}`, map[string]string{"Content-Type": "application/problem+json"}},
	} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			s, roots := tlsFixture(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Cache-Control", "no-store")
				for k, v := range tc.headers {
					w.Header().Set(k, v)
				}
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			})
			bound := identity
			if n == 0 {
				bound.DeviceID = uuid.New()
			}
			c, e := deviceclient.NewRaw(deviceclient.Config{Origin: s.URL, RootCAs: roots}, bound)
			if e != nil {
				t.Fatal(e)
			}
			defer c.Close()
			_, e = c.Inspect(context.Background(), "synthetic-token", valid.BatchID)
			want := deviceclient.ErrUnavailable
			if tc.status == 429 {
				want = deviceclient.ErrRawLimited
			}
			if e != want {
				t.Fatal("unsafe/foreign response accepted", e)
			}
		})
	}
}
