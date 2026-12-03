//go:build integration && linux

package deviceauth_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/rawbatch"
	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/server/httpapi"
	"github.com/crmf/crmf/internal/server/rawreceive"
	"github.com/crmf/crmf/internal/shared/apiclient/ingestcontract"
	"github.com/google/uuid"
)

type rawFixture struct {
	f           *fixture
	service     *rawreceive.Service
	token, root string
	principal   deviceauth.Principal
}

// pairBound follows installer enrollment before pairing; legacy pairing alone
// authenticates a device but grants no authority over an ERP source store.
func (f *fixture) pairBound(t *testing.T) deviceauth.Principal {
	t.Helper()
	reserved := reserveInstaller(t, f, 4)
	p := f.pair(t)
	if p.DeviceID() != reserved {
		t.Fatal("pairing did not preserve the source-bound enrollment")
	}
	return p
}

func rawSetup(t *testing.T) *rawFixture {
	t.Helper()
	f := setup(t)
	p := f.pairBound(t)
	a := f.access(t, p)
	root := t.TempDir()
	if e := os.Chmod(root, 0700); e != nil {
		t.Fatal(e)
	}
	raw, e := rawbatch.NewStore(root, rawreceive.MaxBytes)
	if e != nil {
		t.Fatal(e)
	}
	s, e := rawreceive.New(f.service, raw, "synthetic-raw-1")
	if e != nil {
		t.Fatal(e)
	}
	// Only this nonce-owned synthetic fixture's own rows; never production cleanup.
	t.Cleanup(func() { f.exec(t, "DELETE FROM core.raw_receptions WHERE tenant_id=$1", f.tenant) })
	return &rawFixture{f, s, a.Token, root, p}
}
func (r *rawFixture) metadata(t *testing.T, body []byte) batchmeta.Announcement {
	t.Helper()
	var day string
	if e := r.f.admin.QueryRow(r.f.ctx, `SELECT (statement_timestamp() AT TIME ZONE 'America/Sao_Paulo')::date::text`).Scan(&day); e != nil {
		t.Fatal(e)
	}
	h := sha256.Sum256(body)
	return batchmeta.Announcement{Version: 1, Stream: "sales_items", Track: "hot", Size: int64(len(body)), SHA256: hex.EncodeToString(h[:]), RowCount: 999, WindowFrom: day, WindowTo: day, ConnectorVersion: "synthetic-raw-1"}
}
func encodedRaw(t *testing.T, a batchmeta.Announcement) *bytes.Reader {
	t.Helper()
	b, e := json.Marshal(a)
	if e != nil {
		t.Fatal(e)
	}
	return bytes.NewReader(b)
}
func (r *rawFixture) reserve(t *testing.T, body []byte) rawreceive.Status {
	t.Helper()
	s, e := r.service.Reserve(r.f.ctx, r.token, uuid.New(), encodedRaw(t, r.metadata(t, body)))
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func rawError(t *testing.T, s rawreceive.Status, e, want error) {
	t.Helper()
	if !errors.Is(e, want) || s.BatchID != uuid.Nil || s.RawVerified {
		t.Fatalf("expected zero result and %v, got %v", want, e)
	}
}

type countedRaw struct {
	r     io.Reader
	reads atomic.Int32
}

func (c *countedRaw) Read(b []byte) (int, error) { c.reads.Add(1); return c.r.Read(b) }

func TestDeviceRawReceiverOpaqueConservationRestartAndNoReplay(t *testing.T) {
	r := rawSetup(t)
	body := bytes.Repeat([]byte("opaque-not-Parquet\x00"), 700)
	reserved := r.reserve(t, body)
	if reserved.State != "reserved" || reserved.RawVerified || !reserved.RawOnly || reserved.DeletionAuthorized {
		t.Fatal("reservation claimed receipt/authority")
	}
	// Discard allocation response: recover by original persisted request ID.
	got, e := r.service.Inspect(r.f.ctx, r.token, reserved.RequestID, true)
	if e != nil || got.BatchID != reserved.BatchID {
		t.Fatal("lost reservation response not queryable", e)
	}
	s, e := r.service.Reserve(r.f.ctx, r.token, reserved.RequestID, encodedRaw(t, r.metadata(t, body)))
	rawError(t, s, e, rawreceive.ErrConflict)
	s, e = r.service.Upload(r.f.ctx, r.token, reserved.BatchID, bytes.NewReader(body))
	if e != nil || !s.RawVerified || s.State != "raw_received" || !s.RawOnly || s.DeletionAuthorized || s.Announcement.RowCount != 999 {
		t.Fatal("opaque receipt semantics", e)
	}
	raw, e := rawbatch.NewStore(r.root, rawreceive.MaxBytes)
	if e != nil {
		t.Fatal(e)
	}
	reopened, e := rawreceive.New(r.f.service, raw, "synthetic-raw-1")
	if e != nil {
		t.Fatal(e)
	}
	s, e = reopened.Inspect(r.f.ctx, r.token, reserved.BatchID, false)
	if e != nil || !s.RawVerified {
		t.Fatal("restart/lost upload response not queryable", e)
	}
	input := &countedRaw{r: bytes.NewReader(body)}
	s, e = reopened.Upload(r.f.ctx, r.token, reserved.BatchID, input)
	rawError(t, s, e, rawreceive.ErrConflict)
	if input.reads.Load() != 0 {
		t.Fatal("replayed upload consumed body")
	}
	// Even a positive receipt never tolerates later corruption/missing bytes.
	path := filepath.Join(r.root, r.f.tenant.String(), r.f.store.String(), reserved.BatchID.String()+".parquet")
	if e = os.Chmod(path, 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(path, bytes.Repeat([]byte("x"), len(body)), 0400); e != nil {
		t.Fatal(e)
	}
	if e = os.Chmod(path, 0400); e != nil {
		t.Fatal(e)
	}
	s, e = reopened.Inspect(r.f.ctx, r.token, reserved.BatchID, false)
	rawError(t, s, e, rawreceive.ErrUncertain)
}
func TestDeviceRawReceiverFailedBodiesRemainOneShot(t *testing.T) {
	r := rawSetup(t)
	for _, body := range []string{"shor", "longer", "WRONG"} {
		reserved := r.reserve(t, []byte("right"))
		s, e := r.service.Upload(r.f.ctx, r.token, reserved.BatchID, strings.NewReader(body))
		rawError(t, s, e, rawreceive.ErrUncertain)
		s, e = r.service.Inspect(r.f.ctx, r.token, reserved.BatchID, false)
		if e != nil || s.State != "uploading" || s.RawVerified {
			t.Fatal("failed attempt reset or claimed bytes", e)
		}
		s, e = r.service.Complete(r.f.ctx, r.token, reserved.BatchID)
		rawError(t, s, e, rawreceive.ErrUncertain)
		input := &countedRaw{r: strings.NewReader("right")}
		s, e = r.service.Upload(r.f.ctx, r.token, reserved.BatchID, input)
		rawError(t, s, e, rawreceive.ErrConflict)
		if input.reads.Load() != 0 {
			t.Fatal("failed attempt retried")
		}
	}
}
func TestDeviceRawReceiverReceiptSurvivesDatabaseFinishFailure(t *testing.T) {
	r := rawSetup(t)
	body := []byte("sealed original synthetic bytes")
	reserved := r.reserve(t, body)
	name := "synthetic_raw_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	r.f.exec(t, fmt.Sprintf(`CREATE FUNCTION core.%s() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.tenant_id='%s'::uuid AND NEW.state='raw_received' THEN RAISE EXCEPTION 'synthetic failure after file receipt'; END IF; RETURN NEW; END $$`, name, r.f.tenant))
	r.f.exec(t, fmt.Sprintf(`CREATE TRIGGER %s BEFORE UPDATE ON core.raw_receptions FOR EACH ROW EXECUTE FUNCTION core.%s()`, name, name))
	t.Cleanup(func() {
		r.f.exec(t, fmt.Sprintf(`DROP TRIGGER IF EXISTS %s ON core.raw_receptions; DROP FUNCTION IF EXISTS core.%s()`, name, name))
	})
	s, e := r.service.Upload(r.f.ctx, r.token, reserved.BatchID, bytes.NewReader(body))
	rawError(t, s, e, rawreceive.ErrUncertain)
	s, e = r.service.Inspect(r.f.ctx, r.token, reserved.BatchID, false)
	if e != nil || s.State != "uploading" || !s.RawVerified {
		t.Fatal("sealed raw lost/adopted after DB failure", e)
	}
	r.f.exec(t, fmt.Sprintf(`DROP TRIGGER %s ON core.raw_receptions`, name))
	s, e = r.service.Complete(r.f.ctx, r.token, reserved.BatchID)
	if e != nil || !s.RawVerified || s.State != "raw_received" || s.DeletionAuthorized {
		t.Fatal("explicit completion failed", e)
	}
	s, e = r.service.Complete(r.f.ctx, r.token, reserved.BatchID)
	if e != nil || !s.RawVerified {
		t.Fatal("positive confirmation cannot be reinspected", e)
	}
}
func TestDeviceRawReceiverIsolationRevocationAndDurableRate(t *testing.T) {
	r := rawSetup(t)
	other := rawSetup(t)
	// Both legitimate devices use the SAME server signing authority. A token
	// from another synthetic signer would test key rejection, not isolation.
	other.f.service = r.f.service
	other.token = other.f.access(t, other.principal).Token
	body := []byte("private synthetic")
	reserved := r.reserve(t, body)
	s, e := r.service.Inspect(r.f.ctx, other.token, reserved.BatchID, false)
	rawError(t, s, e, rawreceive.ErrNotFound)
	s, e = r.service.Inspect(r.f.ctx, other.token, reserved.RequestID, true)
	rawError(t, s, e, rawreceive.ErrNotFound)
	reader := &countedRaw{r: bytes.NewReader(body)}
	s, e = r.service.Upload(r.f.ctx, other.token, reserved.BatchID, reader)
	rawError(t, s, e, rawreceive.ErrNotFound)
	if reader.reads.Load() != 0 {
		t.Fatal("foreign payload read")
	}
	r.f.exec(t, `UPDATE core.raw_reception_attempts SET attempts=120 WHERE device_id=$1`, r.principal.DeviceID())
	s, e = r.service.Inspect(r.f.ctx, r.token, reserved.BatchID, false)
	rawError(t, s, e, rawreceive.ErrLimit)
	r.f.exec(t, `UPDATE core.raw_reception_attempts SET window_start=clock_timestamp()-interval '61 seconds' WHERE device_id=$1`, r.principal.DeviceID())
	s, e = r.service.Inspect(r.f.ctx, r.token, reserved.BatchID, false)
	if e != nil || s.State != "reserved" {
		t.Fatal("expired device budget did not reset", e)
	}
	var attempts int
	if e = r.f.admin.QueryRow(r.f.ctx, `SELECT attempts FROM core.raw_reception_attempts WHERE device_id=$1`, r.principal.DeviceID()).Scan(&attempts); e != nil || attempts != 1 {
		t.Fatal("device budget reset incorrectly", e)
	}
	r.f.exec(t, `UPDATE core.devices SET status='revoked',revoked_at=clock_timestamp() WHERE id=$1`, r.principal.DeviceID())
	s, e = r.service.Inspect(r.f.ctx, r.token, reserved.BatchID, false)
	rawError(t, s, e, deviceauth.ErrDenied)
}
func TestDeviceRawReceiverLivePolicyAndImmutableReservation(t *testing.T) {
	r := rawSetup(t)
	body := []byte("raw")
	a := r.metadata(t, body)
	for _, change := range []func(*batchmeta.Announcement){func(a *batchmeta.Announcement) { a.ConnectorVersion = "other" }, func(a *batchmeta.Announcement) { a.WindowFrom = "2020-01-01"; a.WindowTo = a.WindowFrom }, func(a *batchmeta.Announcement) { a.Size = rawreceive.MaxBytes + 1 }} {
		bad := a
		change(&bad)
		s, e := r.service.Reserve(r.f.ctx, r.token, uuid.New(), encodedRaw(t, bad))
		rawError(t, s, e, rawreceive.ErrDenied)
	}
	reserved := r.reserve(t, body)
	if _, e := r.f.core.Exec(r.f.ctx, `UPDATE core.raw_receptions SET sha256=repeat('f',64) WHERE id=$1`, reserved.BatchID); e == nil {
		t.Fatal("immutable descriptor changed")
	}
	if _, e := r.f.core.Exec(r.f.ctx, `DELETE FROM core.raw_receptions WHERE id=$1`, reserved.BatchID); e == nil {
		t.Fatal("runtime can erase receipt history")
	}
	r.f.exec(t, `UPDATE core.subscriptions SET status='past_due' WHERE tenant_id=$1`, r.f.tenant)
	reader := &countedRaw{r: bytes.NewReader(body)}
	s, e := r.service.Upload(r.f.ctx, r.token, reserved.BatchID, reader)
	rawError(t, s, e, rawreceive.ErrDenied)
	if reader.reads.Load() != 0 {
		t.Fatal("inadmissible source read")
	}
	// Identity/state reconciliation is still possible while batch admission stops.
	s, e = r.service.Inspect(r.f.ctx, r.token, reserved.BatchID, false)
	if e != nil || s.State != "reserved" {
		t.Fatal("billing pause hid reservation", e)
	}
}
func TestDeviceRawReceiverConcurrentReservationAndUpload(t *testing.T) {
	r := rawSetup(t)
	body := []byte("concurrent immutable body")
	key := uuid.New()
	a := r.metadata(t, body)
	var wg sync.WaitGroup
	results := make(chan rawreceive.Status, 2)
	errs := make(chan error, 2)
	for range 2 {
		wg.Go(func() { s, e := r.service.Reserve(r.f.ctx, r.token, key, encodedRaw(t, a)); results <- s; errs <- e })
	}
	wg.Wait()
	close(results)
	close(errs)
	var reserved rawreceive.Status
	success, conflict := 0, 0
	for s := range results {
		if s.BatchID != uuid.Nil {
			reserved = s
		}
	}
	for e := range errs {
		if e == nil {
			success++
		} else if errors.Is(e, rawreceive.ErrConflict) {
			conflict++
		} else {
			t.Fatal(e)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatal("duplicate reservation race")
	}
	readers := []*countedRaw{{r: bytes.NewReader(body)}, {r: bytes.NewReader(body)}}
	errs = make(chan error, 2)
	for _, reader := range readers {
		wg.Go(func() { _, e := r.service.Upload(r.f.ctx, r.token, reserved.BatchID, reader); errs <- e })
	}
	wg.Wait()
	close(errs)
	success, conflict = 0, 0
	for e := range errs {
		if e == nil {
			success++
		} else if errors.Is(e, rawreceive.ErrConflict) {
			conflict++
		} else {
			t.Fatal(e)
		}
	}
	if success != 1 || conflict != 1 || (readers[0].reads.Load() > 0) == (readers[1].reads.Load() > 0) {
		t.Fatal("upload race read twice or produced two successes")
	}
}
func TestDeviceRawReceiverReservationBudget(t *testing.T) {
	r := rawSetup(t)
	body := []byte("x")
	a := r.metadata(t, body)
	metadata, _ := json.Marshal(a)
	var count int
	if e := r.f.admin.QueryRow(r.f.ctx, `SELECT count(*) FROM core.raw_receptions`).Scan(&count); e != nil {
		t.Fatal(e)
	}
	r.f.exec(t, `INSERT INTO core.raw_receptions(id,tenant_id,store_id,device_id,request_id,announcement,size_bytes,sha256) SELECT gen_random_uuid(),$1,$2,$3,gen_random_uuid(),$4,1,$5 FROM generate_series(1,$6)`, r.f.tenant, r.f.store, r.principal.DeviceID(), metadata, a.SHA256, 128-count)
	s, e := r.service.Reserve(r.f.ctx, r.token, uuid.New(), encodedRaw(t, a))
	rawError(t, s, e, rawreceive.ErrLimit)
	// Exercise the independent announced-byte budget below the record ceiling.
	r.f.exec(t, `DELETE FROM core.raw_receptions WHERE tenant_id=$1`, r.f.tenant)
	a.Size = rawreceive.MaxBytes
	metadata, _ = json.Marshal(a)
	r.f.exec(t, `INSERT INTO core.raw_receptions(id,tenant_id,store_id,device_id,request_id,announcement,size_bytes,sha256) SELECT gen_random_uuid(),$1,$2,$3,gen_random_uuid(),$4,$5,$6 FROM generate_series(1,16)`, r.f.tenant, r.f.store, r.principal.DeviceID(), metadata, a.Size, a.SHA256)
	a.Size = 1
	s, e = r.service.Reserve(r.f.ctx, r.token, uuid.New(), encodedRaw(t, a))
	rawError(t, s, e, rawreceive.ErrLimit)
}
func TestDeviceRawReceiverAgentSpoolRealTLSAndBrowserGuards(t *testing.T) {
	r := rawSetup(t)
	g, e := httpapi.NewRawReceiverHandler(r.service, nil)
	if e != nil {
		t.Fatal(e)
	}
	origin, client := boundedDeviceTLS(t, g)
	call := func(method, path, content string, body io.Reader, headers http.Header) (int, []byte) {
		t.Helper()
		req, e := http.NewRequestWithContext(r.f.ctx, method, origin+path, body)
		if e != nil {
			t.Fatal(e)
		}
		req.Header.Set("Authorization", "Bearer "+r.token)
		if content != "" {
			req.Header.Set("Content-Type", content)
		}
		for key, values := range headers {
			req.Header[key] = values
		}
		resp, e := client.Do(req)
		if e != nil {
			t.Fatal("native TLS request failed", e)
		}
		defer func() { _ = resp.Body.Close() }()
		data, e := io.ReadAll(io.LimitReader(resp.Body, 16385))
		if e != nil || len(data) > 16384 || resp.Header.Get("Cache-Control") != "no-store" || len(resp.Cookies()) != 0 {
			t.Fatal("unbounded/unsafe response", e)
		}
		return resp.StatusCode, data
	}
	// Exercise the real local agent spool, not a hand-crafted Parquet fixture.
	// This is synthetic Linux module integration, NOT Windows service/upload CLI.
	local, e := spool.Create(r.f.ctx, filepath.Join(t.TempDir(), "spool"), 4)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if e := local.Close(); e != nil {
			t.Error(e)
		}
	})
	a := r.metadata(t, []byte("placeholder"))
	lot, e := local.Begin(r.f.ctx, a.WindowFrom)
	if e != nil {
		t.Fatal(e)
	}
	var rows []spool.Row
	text := func(s string) *string { return &s }
	for i := range 201 {
		rows = append(rows, spool.FromCells([12]*string{text("4"), text(fmt.Sprint(i + 1)), text("10"), text(a.WindowFrom + " 10:00:00"), text("1"), text("12.3000"), nil, text("8"), text("S"), nil, text("N"), text("-3")}))
	}
	if e = lot.Append(r.f.ctx, rows[:200]); e != nil {
		t.Fatal(e)
	}
	if e = lot.Append(r.f.ctx, rows[200:]); e != nil {
		t.Fatal(e)
	}
	sealed, e := lot.Seal(r.f.ctx)
	if e != nil {
		t.Fatal(e)
	}
	owned, body, e := local.ReadReady(r.f.ctx, sealed.ID)
	if e != nil || owned != sealed {
		t.Fatal("sealed source not verified", e)
	}
	a = r.metadata(t, body)
	a.RowCount = sealed.Rows
	if a.SHA256 != sealed.SHA256 || a.Size != sealed.Bytes {
		t.Fatal("agent/receiver descriptor mismatch")
	}
	key := uuid.New()
	code, data := call("POST", "/v1/batches", "application/json", encodedRaw(t, a), http.Header{"Idempotency-Key": {key.String()}})
	var reserved rawreceive.Status
	if code != 201 || json.Unmarshal(data, &reserved) != nil {
		t.Fatalf("TLS reserve: %d %s", code, data)
	}
	code, data = call("PUT", "/v1/batches/"+reserved.BatchID.String()+"/content", "application/octet-stream", bytes.NewReader(body), nil)
	var received rawreceive.Status
	if code != 200 || json.Unmarshal(data, &received) != nil || !received.RawVerified || received.DeletionAuthorized {
		t.Fatalf("TLS upload: %d %s", code, data)
	}
	api, e := ingestcontract.NewClientWithResponses(origin, ingestcontract.WithHTTPClient(client))
	if e != nil {
		t.Fatal(e)
	}
	checked, e := api.InspectRawBatchWithResponse(r.f.ctx, reserved.BatchID, func(_ context.Context, req *http.Request) error {
		req.Header.Set("Authorization", "Bearer "+r.token)
		return nil
	})
	if e != nil || checked.JSON200 == nil || !checked.JSON200.RawVerified || bool(checked.JSON200.DeletionAuthorized) {
		t.Fatal("generated contract/TLS receipt disagrees", e)
	}
	// The raw-only ingress explicitly supports more than the identity 4 KiB cap.
	large := bytes.Repeat([]byte("x"), 8192)
	code, data = call("POST", "/v1/batches", "application/json", encodedRaw(t, r.metadata(t, large)), http.Header{"Idempotency-Key": {uuid.NewString()}})
	var extra rawreceive.Status
	if code != 201 || json.Unmarshal(data, &extra) != nil {
		t.Fatal("larger raw reservation failed")
	}
	code, _ = call("PUT", "/v1/batches/"+extra.BatchID.String()+"/content", "application/octet-stream", bytes.NewReader(large), nil)
	if code != 200 {
		t.Fatal("raw ingress inherited identity body cap", code)
	}
	// Raw confirmation never changes or deletes the sealed local lot.
	kept, original, e := local.ReadReady(r.f.ctx, sealed.ID)
	if e != nil || kept != sealed || !bytes.Equal(original, body) {
		t.Fatal("sender source not retained", e)
	}
	for _, headers := range []http.Header{{"Cookie": {"session=browser"}}, {"Origin": {"https://example.invalid"}}, {"Authorization": {"Bearer " + r.token, "Bearer " + r.token}}, {"Content-Encoding": {"gzip"}}} {
		code, data = call("GET", "/v1/batches/"+reserved.BatchID.String(), "", nil, headers)
		if code < 400 || bytes.Contains(data, []byte(r.token)) {
			t.Fatal("browser/ambiguous credentials accepted or leaked")
		}
	}
	code, _ = call("GET", "/v1/batches/"+reserved.BatchID.String()+"?tenant_id="+r.f.tenant.String(), "", nil, nil)
	if code != 400 {
		t.Fatal("tenant selector accepted")
	}
}
