//go:build integration && linux

package deviceauth_test

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/history"
	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/rawbatch"
	"github.com/crmf/crmf/internal/server/httpapi"
	"github.com/crmf/crmf/internal/server/rawreceive"
	"github.com/crmf/crmf/internal/server/salesingest"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/crmf/crmf/migrations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Exercise the agent's real v3 encoder, durable spool and bounded TLS client
// against E16B's canonical ingress, queue, worker and analytical receipt.
func TestAgentHistoryTransferToCanonicalCentral(t *testing.T) {
	for _, rows := range []int{0, 2} {
		t.Run(fmt.Sprintf("rows_%d", rows), func(t *testing.T) {
			r := rawSetup(t)
			ctx := r.f.ctx
			r.f.exec(t, "UPDATE core.tenants SET schema_version=5 WHERE id=$1", r.f.tenant)
			tenant := historyTenant(t, ctx)
			archive, e := rawbatch.NewStore(r.root, rawreceive.MaxBytes)
			if e != nil {
				t.Fatal(e)
			}
			// rawSetup pins a synthetic connector; this test uses the real agent.
			r.service, e = rawreceive.New(r.f.service, archive, "linxbig-sold-map-v1")
			if e != nil {
				t.Fatal(e)
			}
			cold, e := rawreceive.NewCold(r.service, r.f.core)
			if e != nil {
				t.Fatal(e)
			}
			processor, e := salesingest.NewReceiver(r.service, func(_ context.Context, ref rawbatch.Reference) (*pgxpool.Pool, int32, error) {
				if ref.TenantID != r.f.tenant || ref.StoreID != r.f.store || ref.DeviceID != r.principal.DeviceID() {
					return nil, 0, fmt.Errorf("destination was not server-bound")
				}
				return tenant, 4, nil
			})
			if e != nil {
				t.Fatal(e)
			}
			processor.EnableCold(cold)
			handler, e := httpapi.NewSalesReceiverHandler(r.service, processor, nil)
			if e != nil {
				t.Fatal(e)
			}
			origin, seed := boundedDeviceTLS(t, handler)
			identity := rawprotocol.Identity{DeviceID: r.principal.DeviceID(), TenantID: r.f.tenant, StoreID: r.f.store}
			client, e := deviceclient.NewRaw(deviceclient.Config{Origin: origin, RootCAs: seed.Transport.(*http.Transport).TLSClientConfig.RootCAs}, identity)
			if e != nil {
				t.Fatal(e)
			}
			t.Cleanup(client.Close)
			root := filepath.Join(t.TempDir(), "history")
			local, e := spool.Create(ctx, root, 4)
			if e != nil {
				t.Fatal(e)
			}
			defer func() { _ = local.Close() }()
			today := r.metadata(t, []byte("date only")).WindowFrom
			date, e := time.Parse(time.DateOnly, today)
			if e != nil {
				t.Fatal(e)
			}
			day := date.AddDate(0, 0, -2).Format(time.DateOnly)
			reads := 0
			runner := history.Runner{Local: local, Target: spool.TransferTarget{Origin: origin, Identity: identity}, Sender: client, Token: r.token}
			runner.Capture = func(_ context.Context, got string, consume func([]rawsales.Row) error) (bool, error) {
				reads++
				if got != day {
					return false, fmt.Errorf("unexpected capture day %s", got)
				}
				text := func(s string) *string { return &s }
				for i := 0; i < rows; i++ {
					row := rawsales.FromCells([12]*string{text("4"), text(fmt.Sprint(i + 1)), text("99"), text(day + " 12:00:00"), text("2"), text("10.00"), text("18.00"), text("2"), text("S"), text("N"), text("N"), text("7")})
					if e := consume([]rawsales.Row{row}); e != nil {
						return false, e
					}
				}
				return true, nil
			}
			if done, e := runner.Step(ctx, today, day); e != nil || done {
				t.Fatal("202/received must not confirm the day", done, e)
			}
			// Restart after reception, before application: only poll the receipt.
			if e = local.Close(); e != nil {
				t.Fatal(e)
			}
			local, e = spool.Open(ctx, root, 4)
			if e != nil {
				t.Fatal(e)
			}
			runner.Local = local
			worker, cancel := context.WithCancel(ctx)
			exited := make(chan struct{})
			go func() { defer close(exited); processor.RunCold(worker) }()
			defer func() { cancel(); <-exited }()
			deadline := time.Now().Add(15 * time.Second)
			for {
				// Advance the per-day polling deadline without sleeping 30s.
				if e := local.ClearHistoryRetry(ctx, day); e != nil {
					t.Fatal(e)
				}
				done, e := runner.Step(ctx, today, day)
				if e != nil {
					t.Fatal(e)
				}
				if done {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("canonical worker did not apply generation")
				}
				time.Sleep(100 * time.Millisecond)
			}
			var count int
			if e = tenant.QueryRow(ctx, `SELECT source_row_count FROM store_day_coverage WHERE store_id=$1 AND business_date=$2::date AND status='complete'`, r.f.store, day).Scan(&count); e != nil || count != rows || reads != 1 {
				t.Fatal("wrong durable coverage or ERP reread", count, reads, e)
			}
		})
	}
}

func historyTenant(t *testing.T, ctx context.Context) *pgxpool.Pool {
	t.Helper()
	cfg, e := pgxpool.ParseConfig("user=postgres dbname=crmf_analytics")
	if e != nil {
		t.Fatal(e)
	}
	admin, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(admin.Close)
	schema := "t_history_" + strings.ReplaceAll(uuid.NewString(), "-", "")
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
	for _, path := range []string{"tenant/00002_dash_read_model.sql", "tenant/00003_sales_ingestion.sql", "tenant/00004_source_sale_rows.sql", "tenant/00005_cold_history.sql"} {
		data, e := migrations.Files.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = tenant.Exec(ctx, strings.Split(string(data), "-- +goose Down")[0], pgx.QueryExecModeSimpleProtocol); e != nil {
			t.Fatal(e)
		}
	}
	return tenant
}
