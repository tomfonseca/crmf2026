//go:build integration && linux

package deviceauth_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/rawbatch"
	"github.com/crmf/crmf/internal/server/salesingest"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/crmf/crmf/migrations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/parquet-go/parquet-go"
	"github.com/parquet-go/parquet-go/compress/zstd"
)

func TestDeviceReceivedParquetProcessing(t *testing.T) {
	r := rawSetup(t)
	ctx := r.f.ctx
	cfg, e := pgxpool.ParseConfig("user=postgres dbname=crmf_analytics")
	if e != nil {
		t.Fatal(e)
	}
	admin, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(admin.Close)
	schema := "t_processing_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, e = admin.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+pgx.Identifier{schema}.Sanitize()+" CASCADE")
	})
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	tenant, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(tenant.Close)
	for _, path := range []string{"tenant/00002_dash_read_model.sql", "tenant/00003_sales_ingestion.sql"} {
		data, e := migrations.Files.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = tenant.Exec(ctx, strings.Split(string(data), "-- +goose Down")[0], pgx.QueryExecModeSimpleProtocol); e != nil {
			t.Fatal(e)
		}
	}
	day := r.metadata(t, []byte("date only")).WindowFrom
	cell := func(s string) *string { return &s }
	row := rawsales.FromCells([12]*string{cell("4"), cell("123"), cell("99"), cell(day + " 12:00:00"), cell("2"), cell("10.00"), cell("18.00"), cell("2"), cell("S"), cell("N"), cell("N"), cell("7")})
	var body bytes.Buffer
	w := parquet.NewGenericWriter[rawsales.Row](&body, parquet.Compression(&zstd.Codec{}))
	if _, e = w.Write([]rawsales.Row{row}); e != nil {
		t.Fatal(e)
	}
	if e = w.Close(); e != nil {
		t.Fatal(e)
	}
	a := r.metadata(t, body.Bytes())
	a.RowCount = 1
	reserved, e := r.service.Reserve(ctx, r.token, uuid.New(), encodedRaw(t, a))
	if e != nil {
		t.Fatal(e)
	}
	resolveCalls := 0
	receiver, e := salesingest.NewReceiver(r.service, func(_ context.Context, ref rawbatch.Reference) (*pgxpool.Pool, int32, error) {
		resolveCalls++
		if ref.TenantID != r.f.tenant || ref.StoreID != r.f.store || ref.DeviceID != r.principal.DeviceID() || ref.BatchID != reserved.BatchID {
			t.Fatal("destination was not server-bound")
		}
		return tenant, 4, nil
	})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = receiver.Process(ctx, "invalid", reserved.BatchID); e == nil || resolveCalls != 0 {
		t.Fatal("source/destination used before authentication")
	}
	if _, e = receiver.Process(ctx, r.token, reserved.BatchID); e == nil || resolveCalls != 0 {
		t.Fatal("unreceived reservation processed")
	}
	uploaded, e := r.service.Upload(ctx, r.token, reserved.BatchID, bytes.NewReader(body.Bytes()))
	if e != nil || !uploaded.RawVerified || !uploaded.RawOnly || uploaded.DeletionAuthorized {
		t.Fatal("raw acknowledgement changed", e)
	}
	report, e := receiver.Process(ctx, r.token, reserved.BatchID)
	if e != nil || report.SoldRows != 1 || report.Coverage != "not_established" {
		t.Fatal("received batch did not reach existing read model", e)
	}
	var net string
	if e = tenant.QueryRow(ctx, "SELECT net_amount::text FROM agg_store_day WHERE store_id=$1", r.f.store).Scan(&net); e != nil || net != "18.0000" {
		t.Fatalf("wrong tenant/store total: %s %v", net, e)
	}
	// Explicit processing of the original UUID is idempotent, not a new upload.
	if _, e = receiver.Process(ctx, r.token, reserved.BatchID); e != nil {
		t.Fatal(e)
	}
	wrong, e := salesingest.NewReceiver(r.service, func(context.Context, rawbatch.Reference) (*pgxpool.Pool, int32, error) { return tenant, 5, nil })
	if e != nil {
		t.Fatal(e)
	}
	if _, e = wrong.Process(ctx, r.token, reserved.BatchID); !errors.Is(e, salesingest.ErrBatch) {
		t.Fatal("configured filial mismatch accepted", e)
	}
}
