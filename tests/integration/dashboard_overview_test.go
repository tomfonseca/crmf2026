//go:build integration

package integration

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/crmf/crmf/internal/server/auth"
	"github.com/crmf/crmf/internal/server/tenancy"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type overviewSync struct{}

func (overviewSync) ReadOverviewSync(_ context.Context, ids []uuid.UUID, _ time.Time, _ int) (map[uuid.UUID]string, error) {
	m := map[uuid.UUID]string{}
	for _, id := range ids {
		m[id] = "ok"
	}
	return m, nil
}
func assertOverviewService(t *testing.T, ctx context.Context, admin *pgx.Conn, core, pa *pgxpool.Pool, sessions *auth.Service, manager *tenancy.Manager, tenant, other, plan uuid.UUID) {
	t.Helper()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := admin.Exec(ctx, q, args...); e != nil {
			t.Fatal(e)
		}
	}
	a, b, foreign := uuid.New(), uuid.New(), uuid.New()
	for _, v := range []struct {
		id, tenant uuid.UUID
		name, zone string
	}{{a, tenant, "Synthetic Overview A", "America/Sao_Paulo"}, {b, tenant, "Synthetic Overview B", "America/Manaus"}, {foreign, other, "Synthetic Foreign", "America/Sao_Paulo"}} {
		exec("INSERT INTO core.stores(id,tenant_id,name,code,cnpj,timezone,status) VALUES($1,$2,$3,$4,'00000000000191',$5,'active')", v.id, v.tenant, v.name, v.id.String(), v.zone)
		id := v.id
		t.Cleanup(func() { _, _ = admin.Exec(context.Background(), "DELETE FROM core.stores WHERE id=$1", id) })
	}
	actor := func(role string, store uuid.UUID) context.Context {
		u, g := uuid.New(), uuid.New()
		exec("INSERT INTO auth.users(id,email,name,status)VALUES($1,$2,'Synthetic overview','active')", u, u.String()+"@example.invalid")
		t.Cleanup(func() { _, _ = admin.Exec(context.Background(), "DELETE FROM auth.users WHERE id=$1", u) })
		if store == uuid.Nil {
			exec("INSERT INTO auth.user_grants(id,user_id,role,tenant_id)VALUES($1,$2,$3,$4)", g, u, role, tenant)
		} else {
			exec("INSERT INTO auth.user_grants(id,user_id,role,tenant_id,store_id,seller_code)VALUES($1,$2,$3,$4,$5,CASE WHEN $3='employee' THEN 'synthetic' ELSE NULL END)", g, u, role, tenant, store)
		}
		if role == "store_manager" {
			exec("INSERT INTO auth.user_grants(id,user_id,role,tenant_id,store_id,seller_code)VALUES($1,$2,'employee',$3,$4,'synthetic')", uuid.New(), u, tenant, b)
		}
		raw := sha256.Sum256([]byte(uuid.NewString()))
		digest := sha256.Sum256(raw[:])
		now := time.Now().UTC()
		exec("INSERT INTO auth.user_sessions(id,user_id,token_hash,realm,mfa_verified,last_seen_at,idle_expires_at,expires_at,created_at)VALUES($1,$2,$3,'tenant',false,$4,$5,$6,$4)", uuid.New(), u, digest[:], now, now.Add(15*time.Minute), now.Add(time.Hour))
		c, e := sessions.Authenticate(ctx, base64.RawURLEncoding.EncodeToString(raw[:]), auth.Tenant)
		if e != nil {
			t.Fatal(e)
		}
		return c
	}
	ac, mc, ec := actor("network_admin", uuid.Nil), actor("store_manager", a), actor("employee", a)
	for _, s := range []uuid.UUID{a, b} {
		for _, day := range []string{"2026-10-01", "2026-10-02", "2026-11-01", "2026-11-02"} {
			if _, e := pa.Exec(ac, "INSERT INTO agg_store_day(store_id,business_date,gross_amount,discount_amount,net_amount,quantity,coupons,data_as_of)VALUES($1,$2::date,10.1234,0,10.1234,6,2,'2026-11-03T00:00:00Z')", s, day); e != nil {
				t.Fatal(e)
			}
			if _, e := pa.Exec(ac, "INSERT INTO store_day_coverage(store_id,business_date,coverage_from,coverage_until,status,source_row_count,source_batch_id) VALUES($1,$2::date,$2::date::timestamp AT TIME ZONE 'America/Sao_Paulo',($2::date+1)::timestamp AT TIME ZONE 'America/Sao_Paulo','complete',1,$3)", s, day, uuid.New()); e != nil {
				t.Fatal(e)
			}
		}
	}
	svc := app.NewOverview(core, manager, overviewSync{}).WithClock(func() time.Time { return time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC) })
	r, e := svc.Read(ac, "2026-11-01", "2026-11-30", nil)
	if e != nil {
		t.Fatal(e)
	}
	if r.StoresTotal != 2 || *r.Totals.NetSales != "40.4936" || r.Totals.Previous == nil || r.Daily[2].NetSales != nil || r.Daily[0].PreviousNetSales == nil || r.Margin != nil || r.CompleteDays != 2 {
		t.Fatalf("overview %+v", r)
	}
	if len(r.Stores) != 2 || r.Stores[0].To != "2026-11-02" || r.HistoryFrom == "" {
		t.Fatal("clamping", r)
	}
	r, e = svc.Read(mc, "2026-11-01", "2026-11-30", nil)
	if e != nil || r.StoresTotal != 1 || *r.Totals.NetSales != "20.2468" {
		t.Fatal("manager grants", r, e)
	}
	for _, id := range []uuid.UUID{b, foreign} {
		if _, e = svc.Read(mc, "2026-11-01", "2026-11-30", []uuid.UUID{id}); !errors.Is(e, auth.ErrStoreNotFound) {
			t.Fatal("foreign store", e)
		}
	}
	if _, e = svc.Read(ec, "2026-11-01", "2026-11-30", nil); !errors.Is(e, auth.ErrForbidden) {
		t.Fatal("employee overview", e)
	}
	// Core-only plan must work. No realtime entitlement is ever added.
	var mods []string
	if e = admin.QueryRow(ctx, "SELECT modules FROM core.plans WHERE id=$1", plan).Scan(&mods); e != nil {
		t.Fatal(e)
	}
	for _, m := range mods {
		if m == "realtime" {
			t.Fatal("unexpected realtime fixture")
		}
	}
	if _, e = pa.Exec(ac, "DELETE FROM store_day_coverage WHERE store_id=$1 AND business_date='2026-10-02'", b); e != nil {
		t.Fatal(e)
	}
	r, e = svc.Read(ac, "2026-11-01", "2026-11-30", nil)
	if e != nil || r.Totals.Previous != nil || r.Changes != nil || r.Daily[1].PreviousNetSales != nil {
		t.Fatal("previous hole compared", e)
	}
	midnight := app.NewOverview(core, manager, overviewSync{}).WithClock(func() time.Time { return time.Date(2026, 11, 2, 3, 30, 0, 0, time.UTC) })
	boundary, err := midnight.Read(ac, "2026-11-01", "2026-11-30", nil)
	if err != nil || *boundary.Totals.NetSales != "30.3702" || boundary.Daily[1].StoresWithData != 1 || boundary.Daily[1].PreviousNetSales != nil {
		t.Fatal("store-local cutoff", boundary, err)
	}
	old, err := svc.Read(ac, "2024-11-01", "2024-11-30", nil)
	if err != nil || old.Totals.NetSales != nil || old.DataThrough != nil || old.Totals.Previous != nil {
		t.Fatal("history limit", old, err)
	}
	actual, err := app.NewStoreCatalog(ctx, core)
	if err != nil {
		t.Fatal(err)
	}
	actual = actual.WithStoreReads(manager)
	states, e := actual.ReadOverviewSync(mc, []uuid.UUID{a}, time.Now(), 180)
	if e != nil || states[a] != "none" || len(states) != 1 {
		t.Fatal("tenant sync projection", states, e)
	}
	if _, e = actual.ReadOverviewSync(mc, []uuid.UUID{b}, time.Now(), 180); !errors.Is(e, auth.ErrStoreNotFound) {
		t.Fatal("sync foreign store", e)
	}
}
