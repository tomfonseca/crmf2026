//go:build integration && linux

package deviceauth_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/rawbatch"
	"github.com/crmf/crmf/internal/server/httpapi"
	"github.com/crmf/crmf/internal/server/rawreceive"
	"github.com/crmf/crmf/internal/server/salesingest"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestColdSeparateQueueReceiptAndRestart(t *testing.T) {
	r := rawSetup(t)
	ctx := r.f.ctx
	r.f.exec(t, "UPDATE core.tenants SET schema_version=5 WHERE id=$1", r.f.tenant)
	cold, e := rawreceive.NewCold(r.service, r.f.core)
	if e != nil {
		t.Fatal(e)
	}
	id, _ := uuid.NewV7()
	body := []byte("opaque cold part")
	hash := sha256.Sum256(body)
	a := r.metadata(t, body)
	a.Version = 3
	a.Track = "cold"
	a.Mode = "snapshot"
	a.Generation = id.String()
	a.Part = 1
	a.Parts = 2
	a.DayRows = 2
	a.RowCount = 1
	a.DayChecksum = batchmeta.DayChecksum{Count: 2, Sum: 2, Xor: 0}
	a.SHA256 = hex.EncodeToString(hash[:])
	key := uuid.New()
	first, e := cold.Receive(ctx, r.token, key, a, bytes.NewReader(body))
	if e != nil || first.State != "received" {
		t.Fatal(first, e)
	}
	second, e := cold.Receive(ctx, r.token, uuid.New(), a, bytes.NewReader(body))
	if e != nil || second != first {
		t.Fatal("identity replay", second, e)
	}
	changed := a
	changed.SHA256 = hex.EncodeToString(sha256Bytes([]byte("different")))
	changed.Size = 9
	if _, e = cold.Receive(ctx, r.token, key, changed, bytes.NewReader([]byte("different"))); !errors.Is(e, rawreceive.ErrConflict) {
		t.Fatal("hash conflict", e)
	}
	calls := 0
	apply := func(_ context.Context, parts []rawreceive.ColdPart, _ string, _ []uuid.UUID) (rawreceive.ColdReceipt, error) {
		calls++
		if len(parts) != 2 || !bytes.Equal(parts[0].Data, body) {
			t.Fatal("wrong parts")
		}
		return rawreceive.ColdReceipt{State: "applied"}, nil
	}
	if e = cold.WorkOne(ctx, apply); e != nil || calls != 0 {
		t.Fatal("incomplete generation ran", e)
	}
	receipt, e := cold.Receipt(ctx, r.token, a.WindowFrom, a.Generation)
	if e != nil || receipt.State != "pending" {
		t.Fatal(receipt, e)
	}
	a.Part = 2
	if _, e = cold.Receive(ctx, r.token, uuid.New(), a, bytes.NewReader(body)); e != nil {
		t.Fatal(e)
	}
	restarted, e := rawreceive.NewCold(r.service, r.f.core)
	if e != nil {
		t.Fatal(e)
	}
	if e = restarted.WorkOne(ctx, apply); e != nil || calls != 1 {
		t.Fatal(calls, e)
	}
	if e = restarted.WorkOne(ctx, apply); e != nil || calls != 1 {
		t.Fatal("duplicate worker", calls, e)
	}
	receipt, e = restarted.Receipt(ctx, r.token, a.WindowFrom, a.Generation)
	if e != nil || receipt.State != "applied" {
		t.Fatal(receipt, e)
	}
	var hotAttempts int
	if e = r.f.core.QueryRow(ctx, `SELECT count(*) FROM core.raw_reception_attempts WHERE device_id=$1`, r.principal.DeviceID()).Scan(&hotAttempts); e != nil || hotAttempts != 0 {
		t.Fatal("cold consumed hot budget", hotAttempts, e)
	}
	// The real bounded HTTP ingress exposes the channel and read-only receipt.
	processor, e := salesingest.NewReceiver(r.service, func(context.Context, rawbatch.Reference) (*pgxpool.Pool, int32, error) {
		return nil, 0, errors.New("not used by reception")
	})
	if e != nil {
		t.Fatal(e)
	}
	processor.EnableCold(cold)
	handler, e := httpapi.NewSalesReceiverHandler(r.service, processor, nil)
	if e != nil {
		t.Fatal(e)
	}
	origin, client := boundedDeviceTLS(t, handler)
	meta, _ := json.Marshal(a)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, origin+"/v1/batches/cold", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+r.token)
	req.Header.Set("Idempotency-Key", uuid.NewString())
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-CRMF-Announcement", base64.RawURLEncoding.EncodeToString(meta))
	response, e := client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	_ = response.Body.Close()
	if response.StatusCode != 202 {
		t.Fatal(response.StatusCode)
	}
	req, _ = http.NewRequestWithContext(ctx, http.MethodGet, origin+"/v1/batches/cold/"+a.WindowFrom+"/"+a.Generation, nil)
	req.Header.Set("Authorization", "Bearer "+r.token)
	response, e = client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = response.Body.Close() }()
	var got rawreceive.ColdReceipt
	if e = json.NewDecoder(response.Body).Decode(&got); e != nil || response.StatusCode != 200 || got.State != "applied" {
		t.Fatal(got, response.StatusCode, e)
	}
	next, _ := uuid.NewV7()
	a.Generation = next.String()
	a.Part, a.Parts = 1, 1
	a.DayRows = 1
	a.DayChecksum = batchmeta.DayChecksum{Count: 1, Sum: 1, Xor: 1}
	if _, e = cold.Receive(ctx, r.token, uuid.New(), a, bytes.NewReader(body)); e != nil {
		t.Fatal(e)
	}
	issue := &rawsales.ValidationIssue{Code: "canonical_int32", Field: "produto_id", Part: 1, Row: 2}
	if e = cold.WorkOne(ctx, func(context.Context, []rawreceive.ColdPart, string, []uuid.UUID) (rawreceive.ColdReceipt, error) {
		return rawreceive.ColdReceipt{State: "rejected", Reason: "invalid", Validation: issue}, nil
	}); e != nil {
		t.Fatal(e)
	}
	got, e = cold.Receipt(ctx, r.token, a.WindowFrom, a.Generation)
	if e != nil || got.Validation == nil || *got.Validation != *issue {
		t.Fatalf("validation not durable: %+v %v", got, e)
	}
	for _, optIn := range []bool{false, true} {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, origin+"/v1/batches/cold/"+a.WindowFrom+"/"+a.Generation, nil)
		req.Header.Set("Authorization", "Bearer "+r.token)
		if optIn {
			req.Header.Set("X-CRMF-Cold-Validation", "1")
		}
		response, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		var receipt rawreceive.ColdReceipt
		e = json.NewDecoder(response.Body).Decode(&receipt)
		_ = response.Body.Close()
		if e != nil || response.StatusCode != 200 || receipt.Reason != "invalid" || (receipt.Validation != nil) != optIn {
			t.Fatalf("receipt negotiation failed optIn=%t: %+v %v", optIn, receipt, e)
		}
	}
}
func sha256Bytes(b []byte) []byte { h := sha256.Sum256(b); return h[:] }
