//go:build integration

package integration

import (
	"context"
	"crypto/rand"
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

func assertDashboardService(t *testing.T, ctx context.Context, admin *pgx.Conn, core, pa, pb *pgxpool.Pool, sessions *auth.Service, manager *tenancy.Manager, aID, bID, plan uuid.UUID, platformCtx context.Context) {
	t.Helper()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := admin.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	aStore, bStore := uuid.New(), uuid.New()
	users := []uuid.UUID{}
	defer func() {
		for _, id := range users {
			_, _ = admin.Exec(context.Background(), "DELETE FROM auth.users WHERE id=$1", id)
		}
		for _, id := range []uuid.UUID{aStore, bStore} {
			_, _ = admin.Exec(context.Background(), "DELETE FROM core.stores WHERE id=$1", id)
		}
	}()
	exec("INSERT INTO core.stores(id,tenant_id,code,name,status,timezone,cnpj) VALUES($1,$2,'dash','Synthetic dashboard store','active','UTC','00000000000191'),($3,$4,'dash','Foreign dashboard store','active','UTC','00000000000191')", aStore, aID, bStore, bID)
	actor := func(tenant, store uuid.UUID, managerRole bool) (context.Context, string) {
		t.Helper()
		id := uuid.New()
		users = append(users, id)
		exec("INSERT INTO auth.users(id,email,name,status)VALUES($1,$2,'Synthetic dashboard actor','active')", id, id.String()+"@example.invalid")
		role := "employee"
		var seller any = "own"
		if managerRole {
			role = "store_manager"
			seller = nil
		}
		exec("INSERT INTO auth.user_grants(id,user_id,role,tenant_id,store_id,seller_code)VALUES($1,$2,$5,$3,$4,$6)", uuid.New(), id, tenant, store, role, seller)
		raw := make([]byte, 32)
		if _, err := rand.Read(raw); err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(raw)
		now := time.Now().UTC()
		exec("INSERT INTO auth.user_sessions(id,user_id,token_hash,realm,mfa_verified,last_seen_at,idle_expires_at,expires_at,created_at)VALUES($1,$2,$3,'tenant',true,$4,$5,$6,$4)", uuid.New(), id, digest[:], now, now.Add(15*time.Minute), now.Add(time.Hour))
		token := base64.RawURLEncoding.EncodeToString(raw)
		c, err := sessions.Authenticate(ctx, token, auth.Tenant)
		if err != nil {
			t.Fatal(err)
		}
		return c, token
	}
	aCtx, token := actor(aID, aStore, false)
	bCtx, _ := actor(bID, bStore, false)
	checkReadOnly := func(tx pgx.Tx) error {
		var ro string
		if e := tx.QueryRow(ctx, "SHOW transaction_read_only").Scan(&ro); e != nil {
			return e
		}
		if ro != "on" {
			t.Fatal("store report not read-only")
		}
		return nil
	}
	for _, c := range []context.Context{aCtx, platformCtx} {
		if e := manager.ReadStore(c, aStore, checkReadOnly); e != nil {
			t.Fatal("authorized store read", e)
		}
	}
	called := false
	if e := manager.ReadStore(aCtx, bStore, func(pgx.Tx) error { called = true; return nil }); !errors.Is(e, auth.ErrStoreNotFound) || called {
		t.Fatal("foreign store read admitted", e)
	}
	if e := manager.ReadStore(aCtx, aStore, func(tx pgx.Tx) error {
		_, e := tx.Exec(ctx, "UPDATE agg_store_day SET quantity=quantity WHERE false")
		return e
	}); e == nil {
		t.Fatal("report transaction accepted a write")
	}
	d := app.NewDashboard(core, manager)
	day := time.Now().UTC().AddDate(0, 0, -2)
	day = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	end := day.AddDate(0, 0, 1)
	from, to := day.Format("2006-01-02"), end.Format("2006-01-02")
	read := func() app.DashReport {
		t.Helper()
		r, err := d.Read(aCtx, from, to, aStore)
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Stores) != 1 {
			t.Fatal("store scope", len(r.Stores))
		}
		return r
	}
	empty := read()
	scope, _ := auth.Principal(aCtx)
	if empty.UserID != scope.UserID() || empty.Stores[0].Status != "not_received" || len(empty.Stores[0].Days) != 0 {
		t.Fatal("missing data was fabricated")
	}
	if _, err := d.Read(aCtx, from, to, bStore); !errors.Is(err, auth.ErrStoreNotFound) {
		t.Fatal("foreign store selected", err)
	}
	stamp := time.Now().UTC().Add(-time.Minute).Truncate(time.Second)
	for _, pool := range []*pgxpool.Pool{pa, pb} {
		run := func(q string, args ...any) {
			t.Helper()
			if _, err := pool.Exec(ctx, q, args...); err != nil {
				t.Fatal(err)
			}
		}
		run("INSERT INTO dim_seller(store_id,seller_code)VALUES($1,'own'),($1,'colleague')", aStore)
		run("INSERT INTO dim_product_group(store_id,group_key,label)VALUES($1,'own-group','Own synthetic group'),($1,'private-group','Private colleague group')", aStore)
		run("INSERT INTO store_dataset_status(store_id,dataset,status,validation_status,last_received_at,last_processed_at)VALUES($1,'sales','processed','complete',$2,$2)", aStore, stamp)
		run("INSERT INTO store_day_coverage(store_id,business_date,coverage_from,coverage_until,status,source_row_count,source_batch_id,processed_at) VALUES($1,$2::date,$2::date::timestamptz,$3::date::timestamptz,'complete',0,$4,$5),($1,$3::date,$3::date::timestamptz,$6,'partial',1,$4,$5)", aStore, day, end, uuid.New(), stamp, end.Add(12*time.Hour))
		run("INSERT INTO agg_store_day(store_id,business_date,gross_amount,discount_amount,net_amount,quantity,coupons,data_as_of)VALUES($1,$2,0,0,0,0,0,$4),($1,$3,10,0,10,1,1,$4)", aStore, day, end, stamp)
		net := "-1.2345"
		if pool == pb {
			net = "999999.0001"
		}
		run("INSERT INTO agg_store_seller_day(store_id,business_date,seller_code,gross_amount,discount_amount,net_amount,quantity,coupons,data_as_of)VALUES($1,$2,'own',0,0,0,0,0,$4),($1,$3,'own',$5,0,$5,1,1,$4),($1,$3,'colleague',888888,0,888888,1,1,$4)", aStore, day, end, stamp, net)
		run("INSERT INTO agg_store_seller_group_day(store_id,business_date,seller_code,group_key,net_amount,quantity,data_as_of)VALUES($1,$2,'own','own-group',$4,1,$3),($1,$2,'colleague','private-group',888888,1,$3)", aStore, end, stamp, net)
		run("INSERT INTO seller_targets(store_id,seller_code,period_from,period_to,target_amount)VALUES($1,'own',$2,$3,100),($1,'colleague',$2,$3,888888)", aStore, day, end)
	}
	batch := uuid.New()
	if _, e := pa.Exec(ctx, "INSERT INTO ingested_sales_batches(batch_id,store_id,source_filial,source_sha256,announcement,raw_rows,report)VALUES($1,$2,4,repeat('a',64),jsonb_build_object('window_from',$3::text),'[]','{}')", batch, aStore, end.Format("2006-01-02")); e != nil {
		t.Fatal(e)
	}
	received := app.NewReceivedSalesReader(manager, batch)
	native := d.WithReceivedSales(received)
	nativeReport, nativeErr := native.Read(aCtx, from, to, aStore)
	if nativeErr != nil || nativeReport.MetricBasis != "store" || nativeReport.Metrics.Net == nil || *nativeReport.Metrics.Net != "10.0000" || nativeReport.Metrics.Ticket == nil || *nativeReport.Metrics.Ticket != "10.0000" || nativeReport.Metrics.Share != nil {
		t.Fatal("received batch did not feed native metrics", nativeErr)
	}
	excluded, nativeErr := native.Read(aCtx, from, from, aStore)
	if nativeErr != nil || excluded.Metrics.Net != nil {
		t.Fatal("native metrics ignored date filter", nativeErr)
	}
	foreign, nativeErr := native.Read(bCtx, from, to, bStore)
	if nativeErr != nil || foreign.Metrics.Net != nil {
		t.Fatal("foreign store exposed native metric", nativeErr)
	}
	report := read()
	catalog, e := app.NewStoreCatalog(ctx, core)
	if e != nil {
		t.Fatal(e)
	}
	catalog = catalog.WithReceivedSales(received)
	detail, e := catalog.Get(platformCtx, aStore)
	if e != nil || detail.ReceivedSales == nil || detail.ReceivedSales.Net != "10.0000" {
		t.Fatal("QG totals not attached", e)
	}
	other, e := catalog.Get(platformCtx, bStore)
	if e != nil || other.ReceivedSales != nil {
		t.Fatal("other store received prototype data", e)
	}
	s := report.Stores[0]
	if s.Status != "partial" || len(s.Days) != 2 || s.Days[0].Net == nil || *s.Days[0].Net != "0.0000" || s.Days[1].Net == nil || *s.Days[1].Net != "-1.2345" || s.Days[1].Cost != nil {
		t.Fatal("coverage/precision/unknown cost lost")
	}
	if len(s.Groups) != 1 || s.Groups[0].GroupKey == nil || *s.Groups[0].GroupKey != "own-group" || len(s.Targets) != 1 || s.Targets[0].Validation != "unvalidated" || s.Targets[0].Amount != "100.0000" {
		t.Fatal("colleague exposed or target validation lost")
	}
	processed, parseErr := time.Parse(time.RFC3339Nano, s.Days[1].DataAsOf)
	if parseErr != nil || !processed.Equal(stamp) {
		t.Fatal("processing time replaced by request clock", s.Days[1].DataAsOf)
	}
	assertDashboardHTTPS(t, ctx, d, sessions, pa, token, from, to, aStore)
	bReport, err := d.Read(bCtx, from, to, bStore)
	if err != nil || len(bReport.Stores) != 1 || len(bReport.Stores[0].Days) != 0 {
		t.Fatal("schema isolation", err)
	}
	run := func(q string, args ...any) {
		t.Helper()
		if _, err := pa.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	run("UPDATE store_dataset_status SET status='invalid' WHERE store_id=$1", aStore)
	if r := read(); r.Stores[0].Status != "invalid" || len(r.Stores[0].Days) != 0 {
		t.Fatal("invalid data displayed as valid")
	}
	run("UPDATE store_dataset_status SET status='processed',validation_status='unvalidated' WHERE store_id=$1", aStore)
	if r := read(); r.Stores[0].Status != "unvalidated" || len(r.Stores[0].Groups) != 0 {
		t.Fatal("unvalidated sales became real")
	}
	run("UPDATE store_dataset_status SET validation_status='complete' WHERE store_id=$1", aStore)
	run("UPDATE agg_store_seller_day SET data_as_of=$2 WHERE store_id=$1", aStore, stamp.Add(-time.Minute))
	if r := read(); r.Stores[0].Days[0].Net != nil {
		t.Fatal("stale rollup represented new coverage")
	}
	// A role without an ERP seller link remains explicitly unavailable, not another seller.
	exec("UPDATE auth.user_grants SET role='store_manager',seller_code=NULL WHERE user_id=$1", scope.UserID())
	if _, err = sessions.Authenticate(ctx, token, auth.Tenant); err == nil {
		t.Fatal("grant change did not revoke old session")
	}
	managerCtx, managerToken := actor(aID, aStore, true)
	r, err := d.Read(managerCtx, from, to, aStore)
	if err != nil || r.Stores[0].Status != "seller_link_missing" || len(r.Stores[0].Days) != 0 {
		t.Fatal("missing link invented a seller", err)
	}
	exec("UPDATE core.plans SET modules=ARRAY['export'] WHERE id=$1", plan)
	if _, err = d.Read(managerCtx, from, to, aStore); !errors.Is(err, app.ErrModuleNotInPlan) {
		t.Fatal("module guard", err)
	}
	exec("UPDATE core.plans SET modules=ARRAY['core'] WHERE id=$1", plan)
	exec("UPDATE core.stores SET status='inactive' WHERE id=$1", aStore)
	if _, err = d.Read(aCtx, from, to, aStore); !errors.Is(err, auth.ErrStoreNotFound) {
		t.Fatal("inactive store exposed", err)
	}
	exec("UPDATE core.stores SET status='active' WHERE id=$1", aStore)
	if _, err = sessions.Authenticate(ctx, managerToken, auth.Tenant); err != nil {
		t.Fatal("active manager fixture", err)
	}
	managerScope, _ := auth.Principal(managerCtx)
	exec("UPDATE auth.users SET status='disabled' WHERE id=$1", managerScope.UserID())
	if _, err = sessions.Authenticate(ctx, managerToken, auth.Tenant); err == nil {
		t.Fatal("disabled identity authenticated")
	}
	// The read transaction must not silently turn an underlying database error into [].
	if _, err = pa.Exec(ctx, "ALTER TABLE store_day_coverage RENAME TO unavailable_coverage"); err == nil {
		t.Fatal("restricted role unexpectedly changed schema")
	}
}
