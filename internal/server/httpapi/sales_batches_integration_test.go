//go:build integration

package httpapi

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestHQBatchFailuresAndFreshness(t *testing.T) {
	if os.Getenv("CRMF_DEVICE_ADMIN_TEST") != "1" {
		t.Skip("requires disposable fixture")
	}
	ctx := context.Background()
	probe, e := pgx.Connect(ctx, networkControl)
	if e != nil {
		t.Fatal("fixture unavailable")
	}
	var marker string
	e = probe.QueryRow(ctx, "SELECT current_setting('cluster_name')").Scan(&marker)
	_ = probe.Close(ctx)
	if e != nil || marker != "crmf-device-admin-fixture" {
		t.Fatal("refusing persistent database")
	}
	f := newHTTPFixture(t, false)
	path := "/v1/hq/stores/freshness?tenant_id=" + f.tenant.String()
	if r, _ := f.request(t, "GET", path, nil, false); r.StatusCode != 401 {
		t.Fatal("anonymous allowed")
	}
	f.login(t)
	if r, _ := f.request(t, "GET", path, nil, false); r.StatusCode != 401 {
		t.Fatal("tenant crossed into QG")
	}
	passkey := catalogPlatform(t, f, "platform_admin", nil)
	device, request, batch, stalled, received := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	public, _, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := f.admin.Exec(ctx, q, args...); e != nil {
			t.Fatal(e)
		}
	}
	t.Cleanup(func() {
		for _, q := range []string{"DELETE FROM core.raw_reception_events WHERE tenant_id=$1", "DELETE FROM core.raw_receptions WHERE tenant_id=$1", "DELETE FROM core.devices WHERE tenant_id=$1"} {
			if _, e := f.admin.Exec(ctx, q, f.tenant); e != nil {
				t.Error(e)
			}
		}
	})
	exec("INSERT INTO core.devices(id,tenant_id,store_id,public_key,status,paired_at) VALUES($1,$2,$3,$4,'active',now())", device, f.tenant, f.store, []byte(public))
	insertBatch := func(id, req uuid.UUID, state string) {
		exec(`INSERT INTO core.raw_receptions(id,tenant_id,store_id,device_id,request_id,announcement,size_bytes,sha256,state,created_at) VALUES($1,$2,$3,$4,$5,'{}',1,$6,$7,now()-interval '1 hour')`, id, f.tenant, f.store, device, req, strings.Repeat("a", 64), state)
	}
	insertBatch(batch, request, "uploading")
	insertBatch(stalled, uuid.New(), "reserved")
	insertBatch(received, uuid.New(), "raw_received")
	event := func(reception, req uuid.UUID, step, outcome, code string, age int) {
		exec(`INSERT INTO core.raw_reception_events(tenant_id,store_id,device_id,reception_id,request_id,step,outcome,code,duration_ms,occurred_at) VALUES($1,$2,$3,NULLIF($4::uuid,'00000000-0000-0000-0000-000000000000'),NULLIF($5::uuid,'00000000-0000-0000-0000-000000000000'),$6,$7,$8,12,now()-$9*interval '1 second')`, f.tenant, f.store, device, reception, req, step, outcome, code, age)
	}
	// Request-only event correlates to the batch, but unrelated events must not.
	event(uuid.Nil, request, "reserve", "ok", "ok", 300)
	event(batch, uuid.Nil, "upload", "refused", "hash_mismatch", 100)
	event(received, uuid.Nil, "upload", "ok", "ok", 200)
	event(received, uuid.Nil, "complete", "error", "internal", 50)
	event(uuid.New(), uuid.New(), "inspect", "ok", "ok", 1)
	load := func(id uuid.UUID) app.SalesBatch {
		t.Helper()
		r, raw := f.request(t, "GET", "/v1/hq/batches/"+id.String(), nil, false)
		var b app.SalesBatch
		if r.StatusCode != 200 || json.Unmarshal(raw, &b) != nil {
			t.Fatalf("batch status %d", r.StatusCode)
		}
		return b
	}
	b := load(batch)
	if b.State != "failed" || b.LastErrorCode != "hash_mismatch" || len(b.Attempts) != 2 || b.Attempts[0].DurationMS != 12 {
		t.Fatalf("bad attempts: %+v", b)
	}
	if load(stalled).State != "stalled" || load(received).State != "received" {
		t.Fatal("wrong states")
	}
	catalogPlatform(t, f, "platform_support", passkey)
	if load(batch).State != "failed" {
		t.Fatal("support read")
	}
	r, raw := f.request(t, "GET", path, nil, false)
	var page app.StoreFreshnessPage
	if r.StatusCode != 200 || json.Unmarshal(raw, &page) != nil || len(page.Items) != 1 {
		t.Fatalf("freshness status %d", r.StatusCode)
	}
	fresh := page.Items[0]
	if fresh.StoreID != f.store || fresh.LastSentAt == nil || fresh.LastEventAt == nil || !fresh.LastSentAt.Before(*fresh.LastEventAt) || fresh.LastErrorCode != "internal" || fresh.IntervalSeconds != 0 {
		t.Fatal("incorrect freshness")
	}
	for _, query := range []string{"?tenant_id=" + uuid.NewString(), "?tenant_id=" + uuid.Nil.String(), "?tenant_id=" + f.tenant.String() + "&tenant_id=" + f.tenant.String(), "?extra=1"} {
		res, body := f.request(t, "GET", "/v1/hq/stores/freshness"+query, nil, false)
		if strings.Contains(query, "extra") || strings.Contains(query, "&") || strings.Contains(query, uuid.Nil.String()) {
			if res.StatusCode != 400 {
				t.Fatal("bad filter accepted")
			}
		} else if res.StatusCode != 200 || !strings.Contains(string(body), `"items":[]`) {
			t.Fatal("tenant filter leaked")
		}
	}
	// Effective interval honors the subscription override, and successful
	// inspections above must not replace the actual upload timestamp.
	plan := uuid.New()
	t.Cleanup(func() {
		_, _ = f.admin.Exec(ctx, "DELETE FROM core.subscriptions WHERE tenant_id=$1", f.tenant)
		_, _ = f.admin.Exec(ctx, "DELETE FROM core.plans WHERE id=$1", plan)
	})
	exec(`INSERT INTO core.plans(id,code,name,price_cents,sync_interval_seconds,max_stores,max_users,history_months) VALUES($1,$2,'Synthetic E04',0,60,200,15,6)`, plan, "e04_"+strings.ReplaceAll(plan.String(), "-", ""))
	exec(`INSERT INTO core.subscriptions(id,tenant_id,plan_id,status,overrides) VALUES($1,$2,$3,'active','{"sync_interval_seconds":120}')`, uuid.New(), f.tenant, plan)
	r, raw = f.request(t, "GET", path, nil, false)
	if r.StatusCode != 200 || json.Unmarshal(raw, &page) != nil || page.Items[0].IntervalSeconds != 120 {
		t.Fatal("effective interval missing")
	}
	// Newest-first list remains bounded and last_error clears on a later ok.
	for range 22 {
		event(batch, uuid.Nil, "inspect", "ok", "ok", 0)
	}
	b = load(batch)
	if len(b.Attempts) != 20 || b.LastErrorCode != "" || b.State != "receiving" {
		t.Fatal("event limit/order or recovery state")
	}
	from := time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339)
	to := time.Now().UTC().Format(time.RFC3339)
	if res, _ := f.request(t, "GET", "/v1/hq/batches?tenant_id="+f.tenant.String()+"&from="+from+"&to="+to, nil, false); res.StatusCode != 200 {
		t.Fatal("batch list")
	}
	if res, _ := f.request(t, "PUT", "/v1/hq/stores/"+f.store.String(), map[string]any{}, true); res.StatusCode != 403 {
		t.Fatal("support write allowed")
	}
}
