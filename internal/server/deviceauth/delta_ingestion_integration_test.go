//go:build integration && linux

package deviceauth_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/rawbatch"
	"github.com/crmf/crmf/internal/server/httpapi"
	"github.com/crmf/crmf/internal/server/salesingest"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/crmf/crmf/migrations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/parquet-go/parquet-go"
)

func TestDeviceInlineDeltaEndToEnd(t *testing.T) {
	r := rawSetup(t)
	ctx := r.f.ctx
	p, e := pgxpool.New(ctx, "user=postgres dbname=crmf_analytics")
	if e != nil {
		t.Fatal(e)
	}
	defer p.Close()
	schema := "t_delta_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, e = p.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); e != nil {
		t.Fatal(e)
	}
	defer func() {
		_, _ = p.Exec(context.Background(), "DROP SCHEMA "+pgx.Identifier{schema}.Sanitize()+" CASCADE")
	}()
	cfg := p.Config().Copy()
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	tenant, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer tenant.Close()
	migrateTenant := func(path string) {
		t.Helper()
		data, e := migrations.Files.ReadFile("tenant/" + path)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = tenant.Exec(ctx, strings.Split(string(data), "-- +goose Down")[0], pgx.QueryExecModeSimpleProtocol); e != nil {
			t.Fatal(e)
		}
	}
	migrateTenant("00002_dash_read_model.sql")
	migrateTenant("00003_sales_ingestion.sql")
	receiver, e := salesingest.NewReceiver(r.service, func(_ context.Context, ref rawbatch.Reference) (*pgxpool.Pool, int32, error) {
		if ref.StoreID != r.f.store || ref.TenantID != r.f.tenant || ref.DeviceID != r.principal.DeviceID() || ref.BatchID == uuid.Nil {
			t.Fatal("unbound destination")
		}
		return tenant, 4, nil
	})
	if e != nil {
		t.Fatal(e)
	}
	handler, e := httpapi.NewSalesReceiverHandler(r.service, receiver, nil)
	if e != nil {
		t.Fatal(e)
	}
	origin, client := boundedDeviceTLS(t, handler)
	day := r.metadata(t, []byte("day")).WindowFrom
	cell := func(s string) *string { return &s }
	row := func(id string) rawsales.Row {
		return rawsales.FromCells([12]*string{cell("4"), cell(id), cell("99"), cell(day + " 12:00:00"), cell("2"), cell("10.00"), cell("18.00"), cell("2"), cell("S"), cell("N"), cell("N"), cell("7")})
	}
	wire := func(rows ...rawsales.Row) (batchmeta.Announcement, []byte) {
		t.Helper()
		var b bytes.Buffer
		w := parquet.NewGenericWriter[rawsales.Row](&b)
		if _, e := w.Write(rows); e != nil {
			t.Fatal(e)
		}
		if e := w.Close(); e != nil {
			t.Fatal(e)
		}
		a := r.metadata(t, b.Bytes())
		a.Version = 2
		a.Mode = "delta"
		a.WatermarkFrom = 7
		a.WatermarkTo = 10
		a.RowCount = int64(len(rows))
		return a, b.Bytes()
	}
	post := func(key uuid.UUID, a batchmeta.Announcement, b []byte) *httptest.ResponseRecorder {
		t.Helper()
		meta, _ := json.Marshal(a)
		req, e := http.NewRequestWithContext(ctx, http.MethodPost, origin+"/v1/batches/inline", bytes.NewReader(b))
		if e != nil {
			t.Fatal(e)
		}
		req.Header.Set("Authorization", "Bearer "+r.token)
		req.Header.Set("Idempotency-Key", key.String())
		req.Header.Set("Content-Type", "application/octet-stream")
		req.Header.Set("X-CRMF-Announcement", base64.RawURLEncoding.EncodeToString(meta))
		response, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer func() { _ = response.Body.Close() }()
		out := httptest.NewRecorder()
		out.Code = response.StatusCode
		if _, e = io.Copy(out.Body, response.Body); e != nil {
			t.Fatal(e)
		}
		return out
	}
	a, b := wire(row("1"), row("2"))
	key := uuid.New()
	out := post(key, a, b)
	if out.Code != 503 || !strings.Contains(out.Body.String(), "tenant_upgrade_required") {
		t.Fatal(out.Code, out.Body.String())
	}
	migrateTenant("00004_source_sale_rows.sql")
	var original string
	var receipt rawprotocol.Processing
	for i := 0; i < 10; i++ {
		out = post(key, a, b)
		if out.Code != 200 {
			t.Fatal(out.Code, out.Body.String())
		}
		if i == 0 {
			original = out.Body.String()
			if e = json.Unmarshal(out.Body.Bytes(), &receipt); e != nil || !receipt.Processed || !receipt.Receipt.RawVerified {
				t.Fatal(e)
			}
		} else if out.Body.String() != original {
			t.Fatal("changed replay receipt")
		}
	}
	count := func(table string) int {
		t.Helper()
		var n int
		if e := tenant.QueryRow(ctx, "SELECT count(*) FROM "+pgx.Identifier{table}.Sanitize()).Scan(&n); e != nil {
			t.Fatal(e)
		}
		return n
	}
	if count("ingested_sales_batches") != 1 || count("source_sale_row_changes") != 2 || count("fact_sale_item") != 2 {
		t.Fatal("duplicate application")
	}
	changed := a
	changed.Track = "cold"
	if out = post(key, changed, b); out.Code != 409 {
		t.Fatal("different announcement", out.Code, out.Body.String())
	}
	a2, b2 := wire(row("2"), row("3"))
	if out = post(uuid.New(), a2, b2); out.Code != 200 {
		t.Fatal(out.Code, out.Body.String())
	}
	var net string
	if e = tenant.QueryRow(ctx, `SELECT net_amount::text FROM agg_store_day`).Scan(&net); e != nil || net != "54.0000" {
		t.Fatal(net, e)
	}
	cancelled := row("2")
	cancelled.Cancelled = cell("S")
	ac, bc := wire(cancelled)
	if out = post(uuid.New(), ac, bc); out.Code != 200 {
		t.Fatal(out.Code, out.Body.String())
	}
	// Replaying the OLD batch after a correction must not restore the cancelled row.
	if out = post(key, a, b); out.Code != 200 {
		t.Fatal(out.Code, out.Body.String())
	}
	if e = tenant.QueryRow(ctx, `SELECT net_amount::text FROM agg_store_day`).Scan(&net); e != nil || net != "36.0000" || count("fact_sale_item") != 2 {
		t.Fatal(net, e)
	}
	var attempts, events int
	if e = r.f.admin.QueryRow(ctx, `SELECT attempts FROM core.raw_reception_attempts WHERE device_id=$1`, r.principal.DeviceID()).Scan(&attempts); e != nil || attempts != 15 {
		t.Fatal("inline must charge once", attempts, e)
	}
	if e = r.f.admin.QueryRow(ctx, `SELECT count(*) FROM core.raw_reception_events WHERE device_id=$1 AND step='inline'`, r.principal.DeviceID()).Scan(&events); e != nil || events != 15 {
		t.Fatal("inline event/migration 00037", events, e)
	}
	// Long v2 path uses exactly the same delta processor; v1 tests remain untouched.
	al, bl := wire(row("4"))
	reserved, e := r.service.Reserve(ctx, r.token, uuid.New(), encodedRaw(t, al))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = r.service.Upload(ctx, r.token, reserved.BatchID, bytes.NewReader(bl)); e != nil {
		t.Fatal(e)
	}
	if _, e = receiver.Process(ctx, r.token, reserved.BatchID); e != nil {
		t.Fatal(e)
	}
	if count("ingested_sales_batches") != 4 || count("fact_sale_item") != 3 {
		t.Fatal("long delta path")
	}
}
