//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type syncLedgerFixture struct {
	conn  *pgx.Conn
	reads int
}

func (f *syncLedgerFixture) ReadStore(ctx context.Context, _ uuid.UUID, read func(pgx.Tx) error) error {
	f.reads++
	tx, e := f.conn.Begin(ctx)
	if e != nil {
		return e
	}
	defer func() { _ = tx.Rollback(ctx) }()
	return read(tx)
}
func TestDeviceAdministrationSyncOverviewAndRevoked(t *testing.T) {
	if os.Getenv("CRMF_DEVICE_ADMIN_TEST") != "1" {
		t.Skip("isolated device-admin harness required")
	}
	ctx := context.Background()
	probe, e := pgxpool.New(ctx, networkControl)
	if e != nil {
		t.Fatal(e)
	}
	var marker string
	e = probe.QueryRow(ctx, "SELECT current_setting('cluster_name')").Scan(&marker)
	probe.Close()
	if e != nil || marker != "crmf-device-admin-fixture" {
		t.Fatal("refusing persistent database")
	}
	f := newHTTPFixture(t, false)
	path := "/v1/hq/devices/overview?tenant_id=" + f.tenant.String()
	if r, _ := f.request(t, "GET", path, nil, false); r.StatusCode != 401 {
		t.Fatal("anonymous access")
	}
	f.login(t)
	if r, _ := f.request(t, "GET", path, nil, false); r.StatusCode != 401 {
		t.Fatal("tenant crossed into platform")
	}
	catalogPlatform(t, f, "platform_support", nil)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, e := f.admin.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	plan := uuid.New()
	t.Cleanup(func() {
		cleanDeviceSourceBindings(t, f)
		for _, sql := range []string{"DELETE FROM core.cold_reception_events WHERE device_id IN(SELECT id FROM core.devices WHERE tenant_id=$1)", "DELETE FROM core.cold_parts WHERE device_id IN(SELECT id FROM core.devices WHERE tenant_id=$1)", "DELETE FROM core.cold_generations WHERE tenant_id=$1", "DELETE FROM core.raw_reception_events WHERE tenant_id=$1", "DELETE FROM core.raw_receptions WHERE tenant_id=$1", "DELETE FROM core.device_observations WHERE device_id IN(SELECT id FROM core.devices WHERE tenant_id=$1)", "DELETE FROM core.devices WHERE tenant_id=$1", "DELETE FROM core.device_enrollments WHERE tenant_id=$1", "DELETE FROM core.pairing_codes WHERE store_id IN(SELECT id FROM core.stores WHERE tenant_id=$1)", "DELETE FROM core.subscriptions WHERE tenant_id=$1"} {
			exec(sql, f.tenant)
		}
		exec("DELETE FROM core.stores WHERE tenant_id=$1 AND id<>$2", f.tenant, f.store)
		exec("DELETE FROM core.plans WHERE id=$1", plan)
	})
	exec("INSERT INTO core.plans(id,code,name,price_cents,sync_interval_seconds,max_stores,max_users,history_months,modules)VALUES($1,$2,'Sync fixture',0,30,300,15,12,ARRAY['core','realtime'])", plan, "sync_"+strings.ReplaceAll(plan.String(), "-", ""))
	exec("INSERT INTO core.subscriptions(id,tenant_id,plan_id,status)VALUES($1,$2,$3,'active')", uuid.New(), f.tenant, plan)
	exec("CREATE TEMP TABLE ingested_sales_batches(batch_id uuid,store_id uuid,processed_at timestamptz)")
	exec("CREATE TEMP TABLE store_day_coverage(store_id uuid,business_date date,status text,source_row_count bigint,processed_at timestamptz,coverage_from timestamptz,coverage_until timestamptz)")
	ledger := &syncLedgerFixture{conn: f.admin}
	*f.stores = *f.stores.WithStoreReads(ledger)
	stores := []uuid.UUID{f.store}
	for i := 1; i < 300; i++ {
		id := uuid.New()
		stores = append(stores, id)
		exec("INSERT INTO core.stores(id,tenant_id,code,name,status,cnpj)VALUES($1,$2,$3,$4,'active','00000000000191')", id, f.tenant, fmt.Sprintf("S%03d", i), fmt.Sprintf("Store %03d", i))
	}
	devices := []uuid.UUID{}
	for i := 0; i < 7; i++ {
		id := uuid.New()
		devices = append(devices, id)
		exec("INSERT INTO core.devices(id,tenant_id,store_id,public_key,status,agent_version,arch,paired_at,last_heartbeat_at)VALUES($1,$2,$3,decode(repeat('01',32),'hex'),'active','dev','amd64',statement_timestamp(),statement_timestamp())", id, f.tenant, stores[i])
		telemetry := `{"inventory":{"schema_version":1},"sync":{"interval_seconds":30,"mode":"idle","cycles":""}}`
		if i == 1 {
			exec("UPDATE core.devices SET last_heartbeat_at=statement_timestamp()-interval '301 seconds' WHERE id=$1", id)
		}
		if i == 3 {
			telemetry = `{"sync":{"interval_seconds":30,"mode":"delta","cycles":"a","data_through":"2020-01-01T00:00:00Z"}}`
		}
		if i == 4 {
			telemetry = `{"sync":{"interval_seconds":30,"mode":"delta","cycles":"","history":{"months_target":12,"months_done":7,"percent":62}}}`
		}
		if i == 5 || i == 6 {
			telemetry = `{}`
		}
		exec("INSERT INTO core.device_observations(device_id,heartbeat_at,schema_version,telemetry)SELECT id,last_heartbeat_at,$3,$2::jsonb FROM core.devices WHERE id=$1", id, telemetry, func() int {
			if i == 5 {
				return 2
			}
			if i == 6 {
				return 3
			}
			return 4
		}())
	}
	pairedCode := uuid.New()
	exec("INSERT INTO core.pairing_codes(id,code_hash,store_id,store_version,created_at,expires_at)SELECT $1,decode(repeat('04',32),'hex'),id,version,statement_timestamp(),statement_timestamp()+interval '1 hour' FROM core.stores WHERE id=$2", pairedCode, stores[0])
	exec("INSERT INTO core.device_enrollments(id,store_id,tenant_id,name,pairing_id,created_by,status,source_store)VALUES($1,$2,$3,'Named extractor',$4,$5,'paired',98765)", devices[0], stores[0], f.tenant, pairedCode, f.user)
	// One pending store and one revoked-only store, alongside stores without devices.
	pairing := uuid.New()
	pending := uuid.New()
	exec("INSERT INTO core.pairing_codes(id,code_hash,store_id,store_version,created_at,expires_at)SELECT $1,decode(repeat('02',32),'hex'),id,version,statement_timestamp(),statement_timestamp()+interval '1 hour' FROM core.stores WHERE id=$2", pairing, stores[7])
	exec("INSERT INTO core.device_enrollments(id,store_id,tenant_id,name,pairing_id,created_by)VALUES($1,$2,$3,'Pending extractor',$4,$5)", pending, stores[7], f.tenant, pairing, f.user)
	revoked := uuid.New()
	exec("INSERT INTO core.devices(id,tenant_id,store_id,public_key,status,paired_at,last_heartbeat_at,revoked_at)VALUES($1,$2,$3,decode(repeat('03',32),'hex'),'revoked',statement_timestamp(),statement_timestamp(),statement_timestamp())", revoked, f.tenant, stores[8])
	reception := uuid.New()
	announcement := `{"schema_version":2,"mode":"delta","row_count":2,"window_from":"2026-01-01","window_to":"2026-01-01"}`
	exec("INSERT INTO core.raw_receptions(id,tenant_id,store_id,device_id,request_id,announcement,size_bytes,sha256,state)VALUES($1,$2,$3,$4,$5,$6::jsonb,1,repeat('a',64),'raw_received')", reception, f.tenant, stores[2], devices[2], uuid.New(), announcement)
	exec("INSERT INTO core.raw_reception_events(tenant_id,store_id,device_id,reception_id,step,outcome,code,duration_ms)VALUES($1,$2,$3,$4,'complete','ok','ok',1)", f.tenant, stores[2], devices[2], reception)
	get := func(suffix string) app.DeviceOverview {
		t.Helper()
		r, b := f.request(t, "GET", path+suffix, nil, false)
		var out app.DeviceOverview
		if r.StatusCode != 200 || json.Unmarshal(b, &out) != nil {
			t.Fatalf("overview status=%d %s", r.StatusCode, b)
		}
		return out
	}
	start := time.Now()
	out := get("")
	elapsed := time.Since(start)
	t.Logf("300-store overview: %s", elapsed)
	if elapsed >= 300*time.Millisecond {
		t.Fatalf("300 stores took %s", elapsed)
	}
	want := map[string]int{"all": 300, "ok": 3, "late": 1, "no_contact": 1, "pending": 1, "inspection": 1, "attention": 4, "revoked": 1}
	if fmt.Sprint(out.Counters) != fmt.Sprint(want) {
		t.Fatalf("counters=%v", out.Counters)
	}
	seen := map[uuid.UUID]bool{}
	states := map[string]bool{}
	for {
		for _, v := range out.Items {
			if seen[v.Store.ID] {
				t.Fatal("duplicate pagination")
			}
			seen[v.Store.ID] = true
			states[v.SyncState] = true
		}
		if out.NextCursor == "" {
			break
		}
		out = get("&cursor=" + url.QueryEscape(out.NextCursor))
	}
	if len(seen) != 300 || len(states) != 7 {
		t.Fatalf("seen=%d states=%v", len(seen), states)
	}
	for _, tt := range []struct {
		filter string
		count  int
	}{{"&status=attention", 4}, {"&status=pending", 1}, {"&status=revoked", 1}, {"&q=S001", 1}, {"&q=Pending%20extractor", 1}, {"&q=98765", 1}, {"&q=Named%20extractor", 1}, {"&q=no-match", 0}} {
		p := get(tt.filter)
		if len(p.Items) != tt.count || fmt.Sprint(p.Counters) != fmt.Sprint(want) {
			t.Fatalf("filter %s: %+v", tt.filter, p)
		}
	}
	for _, bad := range []string{"&status=bad", "&q=x&q=y", "&cursor=bad", "&extra=x"} {
		if r, _ := f.request(t, "GET", path+bad, nil, false); r.StatusCode != 400 {
			t.Fatalf("accepted %s", bad)
		}
	}
	detail := "/v1/hq/stores/" + stores[8].String() + "/devices/" + revoked.String() + "/sync"
	r, b := f.request(t, "GET", detail, nil, false)
	if r.StatusCode != 200 || !strings.Contains(string(b), `"revoked_at"`) || strings.Contains(string(b), `"history"`) {
		t.Fatalf("revoked detail %d %s", r.StatusCode, b)
	}
	if ledger.reads > 25 {
		t.Fatalf("N+1 ledger reads=%d", ledger.reads)
	}
	pendingPath := "/v1/hq/stores/" + stores[7].String() + "/devices/" + pending.String() + "/sync"
	if r, b := f.request(t, "GET", pendingPath, nil, false); r.StatusCode != 200 || !strings.Contains(string(b), `"sync_state":"pending"`) {
		t.Fatalf("pending detail %d %s", r.StatusCode, b)
	}
	for i := 0; i < 12; i++ {
		id := uuid.New()
		exec("INSERT INTO core.raw_receptions(id,tenant_id,store_id,device_id,request_id,announcement,size_bytes,sha256,state,created_at)VALUES($1,$2,$3,$4,$5,$6::jsonb,1,repeat('b',64),'raw_received',statement_timestamp()-interval '5 minutes')", id, f.tenant, stores[6], devices[6], uuid.New(), announcement)
		exec("INSERT INTO ingested_sales_batches(batch_id,store_id,processed_at)VALUES($1,$2,statement_timestamp()-interval '2 minutes')", id, stores[6])
	}
	legacyPath := "/v1/hq/stores/" + stores[6].String() + "/devices/" + devices[6].String() + "/sync"
	for _, version := range []int{1, 2, 3} {
		var telem any
		if version > 1 {
			telem = `{}`
		}
		exec("UPDATE core.device_observations SET schema_version=$2,telemetry=$3::jsonb WHERE device_id=$1", devices[6], version, telem)
		r, b := f.request(t, "GET", legacyPath, nil, false)
		var d app.DeviceSyncDetail
		if r.StatusCode != 200 || json.Unmarshal(b, &d) != nil || d.SyncState != "late" || len(d.Batches) != 10 || d.InspectionCount != 0 || d.DataAgeSeconds == nil || *d.DataAgeSeconds < 120 {
			t.Fatalf("legacy %d: %d %s", version, r.StatusCode, b)
		}
		if d.Batches[0].Status != "applied" || strings.Contains(string(b), "new_sales") || strings.Contains(string(b), "cancellations") || strings.Contains(string(b), `"history"`) {
			t.Fatal("fabricated ledger summary", string(b))
		}
	}
	if r, _ := f.request(t, "GET", "/v1/hq/stores/"+stores[9].String()+"/devices/"+devices[6].String()+"/sync", nil, false); r.StatusCode != 404 {
		t.Fatal("cross-store detail")
	}
	checkDeviceBatchDetail(t, f, stores[2], devices[2], reception)
	checkDeviceBatchCORS(t, f, stores[2], devices[2], reception)
	checkDeviceBatchV4(t, f, stores[2], devices[2], reception)
}
