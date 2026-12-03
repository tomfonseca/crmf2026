//go:build integration && linux

package deviceauth_test

import (
	"errors"
	"net/http"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/agent/transfer"
	"github.com/crmf/crmf/internal/server/httpapi"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

func transferLocal(t *testing.T, r *rawFixture) (*spool.Store, string, spool.Receipt) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "spool")
	s, e := spool.Create(r.f.ctx, root, 4)
	if e != nil {
		t.Fatal(e)
	}
	day := r.metadata(t, []byte("x")).WindowFrom
	lot, e := s.Begin(r.f.ctx, day)
	if e != nil {
		t.Fatal(e)
	}
	text := func(s string) *string { return &s }
	row := spool.FromCells([12]*string{text("4"), text("1"), text("10"), text(day + " 10:00:00"), text("1"), text("12.3000"), nil, text("8"), text("S"), nil, text("N"), text("-3")})
	if e = lot.Append(r.f.ctx, []spool.Row{row}); e != nil {
		t.Fatal(e)
	}
	sealed, e := lot.Seal(r.f.ctx)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, root, sealed
}
func transferHTTPS(t *testing.T, r *rawFixture, dropReserve, dropUpload bool) (*deviceclient.RawClient, *atomic.Int32, *atomic.Int32) {
	t.Helper()
	inner, e := httpapi.NewRawReceiverHandler(r.service, nil)
	if e != nil {
		t.Fatal(e)
	}
	var reserveOnce, uploadOnce atomic.Bool
	reserves, uploads := new(atomic.Int32), new(atomic.Int32)
	// Extra native ingress has 4 KiB cap; these one-row synthetic Parquets fit.
	// Production raw-only ingress retains its separately tested 4 MiB cap.
	outer, e := httpapi.NewDeviceIngress(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == "POST" && req.URL.Path == "/v1/batches" {
			reserves.Add(1)
			if dropReserve {
				w = &lostCommittedResponse{ResponseWriter: w, once: &reserveOnce}
			}
		}
		if req.Method == "PUT" {
			uploads.Add(1)
			if dropUpload {
				w = &lostCommittedResponse{ResponseWriter: w, once: &uploadOnce}
			}
		}
		inner.ServeHTTP(w, req)
	}), nil, httpapi.DefaultDeviceIngressLimits())
	if e != nil {
		t.Fatal(e)
	}
	origin, seed := boundedDeviceTLS(t, outer)
	roots := seed.Transport.(*http.Transport).TLSClientConfig.RootCAs
	identity := rawprotocol.Identity{DeviceID: r.principal.DeviceID(), TenantID: r.f.tenant, StoreID: r.f.store}
	c, e := deviceclient.NewRaw(deviceclient.Config{Origin: origin, RootCAs: roots}, identity)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(c.Close)
	return c, reserves, uploads
}
func TestDeviceDurableTransferSealedSpoolTLSAndLostAcknowledgements(t *testing.T) {
	for _, tc := range []struct {
		name            string
		reserve, upload bool
	}{{"normal", false, false}, {"lost_reservation_ack", true, false}, {"lost_upload_ack", false, true}} {
		t.Run(tc.name, func(t *testing.T) {
			r := rawSetup(t)
			s, root, sealed := transferLocal(t, r)
			if sealed.Bytes > 4096 {
				t.Fatal("one-row fixture exceeds outer fault-hook ingress cap")
			}
			c, reserves, uploads := transferHTTPS(t, r, tc.reserve, tc.upload)
			prepared, e := transfer.Prepare(r.f.ctx, s, sealed.ID, c, "hot", "synthetic-raw-1")
			if e != nil {
				t.Fatal(e)
			}
			got, e := transfer.Send(r.f.ctx, s, sealed.ID, c, r.token)
			if !tc.reserve && !tc.upload {
				if e != nil || got.State != "raw_received" {
					t.Fatal("durable send failed", e)
				}
			} else {
				if !errors.Is(e, transfer.ErrUnconfirmed) || got.RequestID != uuid.Nil {
					t.Fatal("lost acknowledgement reported success", e)
				}
				if e = s.Close(); e != nil {
					t.Fatal(e)
				}
				s, e = spool.Open(r.f.ctx, root, 4)
				if e != nil {
					t.Fatal(e)
				}
				defer s.Close()
				records, e := s.Transfers(r.f.ctx)
				if e != nil || len(records) != 1 || records[0].RequestID != prepared.RequestID {
					t.Fatal("original intent lost", e)
				}
				if _, e = transfer.Send(r.f.ctx, s, sealed.ID, c, r.token); e != transfer.ErrUnconfirmed || reserves.Load() != 1 {
					t.Fatal("restart replayed POST")
				}
				got, e = transfer.Reconcile(r.f.ctx, s, sealed.ID, c, r.token)
				if e != nil {
					t.Fatal("positive explicit query failed", e)
				}
				if tc.reserve {
					if got.State != "reserved" {
						t.Fatal("query sent body implicitly")
					}
					got, e = transfer.UploadReserved(r.f.ctx, s, sealed.ID, c, r.token)
					if e != nil {
						t.Fatal(e)
					}
				}
				if got.State != "raw_received" {
					t.Fatal("positive receipt not persisted")
				}
			}
			got, e = transfer.Reconcile(r.f.ctx, s, sealed.ID, c, r.token)
			if e != nil || got.State != "raw_received" || reserves.Load() != 1 || uploads.Load() != 1 {
				t.Fatal("wrong transfer effect count", e)
			}
			kept, _, e := s.ReadReady(r.f.ctx, sealed.ID)
			if e != nil || kept != sealed || !kept.LocalOnly {
				t.Fatal("source deleted/promoted", e)
			}
		})
	}
}
func TestDeviceDurableTransferMissingLookupNeverAuthorizesReplay(t *testing.T) {
	r := rawSetup(t)
	s, _, sealed := transferLocal(t, r)
	c, reserves, uploads := transferHTTPS(t, r, false, false)
	record, e := transfer.Prepare(r.f.ctx, s, sealed.ID, c, "hot", "synthetic-raw-1")
	if e != nil {
		t.Fatal(e)
	}
	record, e = s.AdvanceTransfer(r.f.ctx, record, "reserve_attempted", uuid.Nil)
	if e != nil {
		t.Fatal(e)
	}
	// Simulate exit AFTER durable intent, BEFORE network: even a true 404 does not
	// authorize automatic replay or resetting the original UUID.
	if _, e = transfer.Reconcile(r.f.ctx, s, sealed.ID, c, r.token); e != transfer.ErrUnconfirmed {
		t.Fatal("negative lookup became authority")
	}
	if _, e = transfer.Send(r.f.ctx, s, sealed.ID, c, r.token); e != transfer.ErrUnconfirmed {
		t.Fatal("uncertain send restarted")
	}
	records, e := s.Transfers(r.f.ctx)
	if e != nil || len(records) != 1 || records[0] != record || reserves.Load() != 0 || uploads.Load() != 0 {
		t.Fatal("missing lookup changed identity/effects", e)
	}
}
