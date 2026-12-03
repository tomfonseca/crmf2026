//go:build integration && linux

package deviceauth_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"testing"

	"github.com/crmf/crmf/internal/rawbatch"
	"github.com/crmf/crmf/internal/server/db/control"
	"github.com/crmf/crmf/internal/server/httpapi"
	"github.com/crmf/crmf/internal/server/rawreceive"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func rawEventsSetup(t *testing.T) *rawFixture {
	t.Helper()
	f := setup(t)
	reserveInstaller(t, f, 4)
	p := f.pair(t)
	token := f.access(t, p).Token
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	store, err := rawbatch.NewStore(root, rawreceive.MaxBytes)
	if err != nil {
		t.Fatal(err)
	}
	service, err := rawreceive.New(f.service, store, "synthetic-raw-1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		f.exec(t, "DELETE FROM core.raw_reception_events WHERE tenant_id=$1", f.tenant)
		f.exec(t, "DELETE FROM core.raw_receptions WHERE tenant_id=$1", f.tenant)
	})
	return &rawFixture{f, service, token, root, p}
}

func rawEvent(t *testing.T, r *rawFixture, step, outcome, code string) control.CoreRawReceptionEvent {
	t.Helper()
	events, err := control.New(r.f.core).ListDeviceRawEvents(r.f.ctx, control.ListDeviceRawEventsParams{DeviceID: pgtype.UUID{Bytes: r.principal.DeviceID(), Valid: true}, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatal("missing independently committed event")
	}
	e := events[0]
	if e.Step != step || e.Outcome != outcome || e.Code != code || e.DurationMs < 0 || e.TenantID.Bytes != r.f.tenant || e.StoreID.Bytes != r.f.store {
		t.Fatalf("unexpected event: step=%s outcome=%s code=%s", e.Step, e.Outcome, e.Code)
	}
	return e
}

func TestDeviceRawEventsOutcomesAndNoReplay(t *testing.T) {
	r := rawEventsSetup(t)
	body := []byte("right")
	reserved := r.reserve(t, body)
	event := rawEvent(t, r, "reserve", "ok", "ok")
	if event.RequestID.Bytes != reserved.RequestID || event.ReceptionID.Bytes != reserved.BatchID {
		t.Fatal("reservation correlation lost")
	}
	s, e := r.service.Upload(r.f.ctx, r.token, reserved.BatchID, bytes.NewReader([]byte("WRONG")))
	rawError(t, s, e, rawreceive.ErrUncertain)
	rawEvent(t, r, "upload", "refused", "hash_mismatch")
	s, e = r.service.Inspect(r.f.ctx, r.token, reserved.BatchID, false)
	if e != nil || s.State != "uploading" || s.RawVerified {
		t.Fatal("bad hash advanced reception or enabled replay", e)
	}
	rawEvent(t, r, "inspect", "ok", "ok")
	input := &countedRaw{r: bytes.NewReader(body)}
	s, e = r.service.Upload(r.f.ctx, r.token, reserved.BatchID, input)
	rawError(t, s, e, rawreceive.ErrConflict)
	if input.reads.Load() != 0 {
		t.Fatal("replay consumed body")
	}
	rawEvent(t, r, "upload", "refused", "conflict")
	short := r.reserve(t, body)
	s, e = r.service.Upload(r.f.ctx, r.token, short.BatchID, bytes.NewReader([]byte("shor")))
	rawError(t, s, e, rawreceive.ErrUncertain)
	rawEvent(t, r, "upload", "refused", "size_mismatch")
	bad := r.metadata(t, body)
	bad.WindowFrom = "2000-01-01"
	bad.WindowTo = bad.WindowFrom
	s, e = r.service.Reserve(r.f.ctx, r.token, uuid.New(), encodedRaw(t, bad))
	rawError(t, s, e, rawreceive.ErrDenied)
	event = rawEvent(t, r, "reserve", "refused", "window_invalid")
	if event.ReceptionID.Valid {
		t.Fatal("failed reservation invented reception")
	}
	reserved = r.reserve(t, body)
	if _, e = r.service.Upload(r.f.ctx, r.token, reserved.BatchID, bytes.NewReader(body)); e != nil {
		t.Fatal(e)
	}
	rawEvent(t, r, "upload", "ok", "ok")
	if _, e = r.service.Complete(r.f.ctx, r.token, reserved.BatchID); e != nil {
		t.Fatal(e)
	}
	rawEvent(t, r, "complete", "ok", "ok")
	a := r.metadata(t, body)
	windowed, e := r.service.WithWindow(rawreceive.Window{Identity: rawprotocol.Identity{TenantID: r.f.tenant, StoreID: r.f.store, DeviceID: r.principal.DeviceID()}, Day: a.WindowFrom, Track: "hot"})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = windowed.CaptureAuthorization(r.f.ctx, r.token); e != nil {
		t.Fatal(e)
	}
	rawEvent(t, r, "capture_authorization", "ok", "ok")
	var before, after int
	if e = r.f.admin.QueryRow(r.f.ctx, "SELECT count(*) FROM core.raw_reception_events WHERE device_id=$1", r.principal.DeviceID()).Scan(&before); e != nil {
		t.Fatal(e)
	}
	r.f.exec(t, "UPDATE core.raw_reception_attempts SET attempts=120 WHERE device_id=$1", r.principal.DeviceID())
	s, e = r.service.Inspect(r.f.ctx, r.token, reserved.BatchID, false)
	rawError(t, s, e, rawreceive.ErrLimit)
	if e = r.f.admin.QueryRow(r.f.ctx, "SELECT count(*) FROM core.raw_reception_events WHERE device_id=$1", r.principal.DeviceID()).Scan(&after); e != nil || after != before {
		t.Fatal("rate refusal created an event", e)
	}
}

func TestDeviceRawEventsInsertFailureDoesNotChangeHTTP(t *testing.T) {
	r := rawEventsSetup(t)
	handler, err := httpapi.NewRawReceiverHandler(r.service, nil)
	if err != nil {
		t.Fatal(err)
	}
	origin, client := boundedDeviceTLS(t, handler)
	r.f.exec(t, "REVOKE INSERT ON core.raw_reception_events FROM crmf_core")
	t.Cleanup(func() { r.f.exec(t, "GRANT INSERT ON core.raw_reception_events TO crmf_core") })
	request, err := http.NewRequestWithContext(r.f.ctx, "POST", origin+"/v1/batches", encodedRaw(t, r.metadata(t, []byte("right"))))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+r.token)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", uuid.NewString())
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	if _, err = io.Copy(io.Discard, response.Body); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusCreated {
		t.Fatal("event failure changed HTTP result", response.StatusCode)
	}
	var count int
	if err = r.f.admin.QueryRow(context.Background(), "SELECT count(*) FROM core.raw_receptions WHERE device_id=$1", r.principal.DeviceID()).Scan(&count); err != nil || count != 1 {
		t.Fatal("event failure rolled back reception", err)
	}
	if err = r.f.admin.QueryRow(r.f.ctx, "SELECT count(*) FROM core.raw_reception_events WHERE device_id=$1", r.principal.DeviceID()).Scan(&count); err != nil || count != 0 {
		t.Fatal("INSERT failure was not simulated", err)
	}
}

func TestDeviceRawEventsAppendOnlyRole(t *testing.T) {
	r := rawEventsSetup(t)
	r.reserve(t, []byte("right"))
	for _, query := range []string{"UPDATE core.raw_reception_events SET code='invalid' WHERE device_id=$1", "DELETE FROM core.raw_reception_events WHERE device_id=$1"} {
		if _, err := r.f.core.Exec(r.f.ctx, query, r.principal.DeviceID()); err == nil {
			t.Fatal("runtime mutated event history")
		}
	}
	rawEvent(t, r, "reserve", "ok", "ok")
}
