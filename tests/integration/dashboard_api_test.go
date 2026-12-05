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
	if empty.UserID != scope.UserID() || empty.Metrics.Status != "partial" || empty.Metrics.Net != nil || len(empty.Stores[0].Days) != 2 || empty.Stores[0].Days[0].Coverage != "none" {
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
	report := read()
	s := report.Stores[0]
	if report.MetricBasis != "store" || report.PersonalUnavailableReason == "" || s.SellerLinked ||
		len(report.Goals) != 0 || len(s.Groups) != 0 || len(s.Targets) != 0 ||
		report.Metrics.Share != nil || report.Metrics.CouponShare != nil || report.Metrics.Target != nil {
		t.Fatal("personal projection leaked into store report")
	}
	if s.Status != "partial" || len(s.Days) != 2 ||
		s.Days[0].Coverage != "complete" || s.Days[0].Net == nil || *s.Days[0].Net != "0.0000" ||
		s.Days[1].Coverage != "partial" || s.Days[1].Net == nil || *s.Days[1].Net != "10.0000" || s.Days[1].Cost != nil {
		t.Fatal("coverage/precision/unknown cost lost")
	}
	processed, parseErr := time.Parse(time.RFC3339Nano, s.Days[1].DataAsOf)
	if parseErr != nil || !processed.Equal(stamp) {
		t.Fatal("processing time replaced by request clock", s.Days[1].DataAsOf)
	}
	assertDashboardHTTPS(t, ctx, d, sessions, pa, token, from, to, aStore)
	bReport, err := d.Read(bCtx, from, to, bStore)
	if err != nil || len(bReport.Stores) != 1 || bReport.Metrics.Net != nil {
		t.Fatal("schema isolation", err)
	}
	assertStoreHistory(t, ctx, aCtx, d, pa, aStore, stamp, day)
	assertFullMonthHistoryBoundary(t, ctx, aCtx, d, core, pa, aID, aStore, stamp)
	// A role without an ERP seller link sees the same store totals, not another seller.
	exec("UPDATE auth.user_grants SET role='store_manager',seller_code=NULL WHERE user_id=$1", scope.UserID())
	if _, err = sessions.Authenticate(ctx, token, auth.Tenant); err == nil {
		t.Fatal("grant change did not revoke old session")
	}
	managerCtx, managerToken := actor(aID, aStore, true)
	r, err := d.Read(managerCtx, from, to, aStore)
	if err != nil || r.MetricBasis != "store" || r.Stores[0].SellerLinked || r.Metrics.Net == nil || *r.Metrics.Net != "10.0000" {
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

func assertFullMonthHistoryBoundary(t *testing.T, ctx, authCtx context.Context, d *app.Dashboard, core, tenant *pgxpool.Pool, tenantID, storeID uuid.UUID, stamp time.Time) {
	t.Helper()
	tx, err := core.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	policy, err := app.DevicePolicy(ctx, tx, tenantID)
	if err != nil || policy == nil {
		t.Fatal("agent plan policy", err)
	}
	first, err := time.Parse(time.DateOnly, policy.HistoryFrom)
	if err != nil || first.Day() != 1 {
		t.Fatal("agent policy did not start on day one", policy.HistoryFrom, err)
	}
	before := first.AddDate(0, 0, -1).Format(time.DateOnly)
	_, err = tenant.Exec(ctx, `INSERT INTO agg_store_day(store_id,business_date,gross_amount,discount_amount,net_amount,quantity,coupons,data_as_of)
VALUES ($1,$2::date,99,0,99,1,1,$4),($1,$3::date,5,0,5,1,1,$4)`, storeID, before, policy.HistoryFrom, stamp)
	if err != nil {
		t.Fatal(err)
	}
	r, err := d.Read(authCtx, before, first.AddDate(0, 1, -1).Format(time.DateOnly), storeID)
	if err != nil || len(r.Stores) != 1 {
		t.Fatal("Dash boundary", err)
	}
	s := r.Stores[0]
	if r.HistoryFrom != policy.HistoryFrom || s.From != r.HistoryFrom ||
		len(s.Days) != first.AddDate(0, 1, -1).Day() || s.Days[0].Date != s.From ||
		r.Metrics.Net == nil || *r.Metrics.Net != "5.0000" {
		t.Fatalf("Dash did not read the same full month as the agent: %q, %q, %d days, net %v", r.HistoryFrom, s.From, len(s.Days), r.Metrics.Net)
	}
}

func assertStoreHistory(t *testing.T, ctx, authCtx context.Context, d *app.Dashboard, pool *pgxpool.Pool, id uuid.UUID, stamp, day time.Time) {
	t.Helper()
	first := time.Date(day.Year(), day.Month()-3, 1, 0, 0, 0, 0, time.UTC)
	second, third := first.AddDate(0, 1, 0), first.AddDate(0, 2, 0)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO agg_store_day(store_id,business_date,gross_amount,discount_amount,net_amount,quantity,coupons,data_as_of)
	VALUES ($1,$2,12,2,10,2,1,$5),($1,$3,25,5,20,4,2,$5),($1,$4,35,5,30,6,3,$5)`, id, first, second, third, stamp)
	exec(`INSERT INTO store_day_coverage(store_id,business_date,coverage_from,coverage_until,status,source_row_count,source_batch_id,processed_at)
	SELECT $1,d::date,d,d+interval '1 day','complete',0,$4,$5
	FROM generate_series($2::timestamptz,$3::timestamptz - interval '1 day', interval '1 day') d`, id, second, third, uuid.New(), stamp)
	read := func(from, to time.Time) app.DashReport {
		t.Helper()
		r, err := d.Read(authCtx, from.Format(time.DateOnly), to.Format(time.DateOnly), id)
		if err != nil || len(r.Stores) != 1 {
			t.Fatal("history read", err)
		}
		return r
	}
	outOfHistory := read(first.AddDate(-2, 0, 0), first.AddDate(-2, 1, -1))
	if len(outOfHistory.Stores[0].Days) != 0 || outOfHistory.Metrics.Status != "not_received" || outOfHistory.Metrics.Net != nil {
		t.Fatal("days invented beyond the plan history")
	}
	thirdEnd := third.AddDate(0, 1, -1)
	r := read(first, thirdEnd)
	if len(r.Series) != 3 || r.Series[0].Status != "partial" || r.Series[1].Status != "complete" || r.Series[2].Status != "partial" ||
		r.Metrics.Status != "partial" || r.Metrics.Net == nil || *r.Metrics.Net != "60.0000" ||
		r.Metrics.Coupons == nil || *r.Metrics.Coupons != "6.0000" || r.Metrics.Quantity == nil || *r.Metrics.Quantity != "12.0000" ||
		r.Metrics.Ticket == nil || *r.Metrics.Ticket != "10.0000" {
		t.Fatalf("multi-month projection: %+v", r.Metrics)
	}
	for i, amount := range []string{"10.0000", "20.0000", "30.0000"} {
		if r.Series[i].Net == nil || *r.Series[i].Net != amount {
			t.Fatal("wrong monthly sum", r.Series[i].Month)
		}
	}
	days := r.Stores[0].Days
	if days[0].Gross == nil || *days[0].Gross != "12.0000" || days[0].Discount == nil || *days[0].Discount != "2.0000" ||
		days[1].Coverage != "none" || days[1].Net != nil || days[1].Gross != nil || days[1].Coupons != nil || days[1].Quantity != nil {
		t.Fatal("missing data was invented or aggregate fields lost")
	}
	if current := read(third, third.AddDate(0, 0, 1)); current.PreviousMetrics == nil ||
		current.PreviousMetrics.Net == nil || *current.PreviousMetrics.Net != "20.0000" ||
		current.NetChange == nil || *current.NetChange != "50.0000" {
		t.Fatal("complete previous period did not yield a comparison")
	}
	exec("UPDATE agg_store_day SET cost_amount=5,cost_status='complete' WHERE store_id=$1 AND business_date=$2::date", id, second)
	known := read(second, second)
	if known.Stores[0].Days[0].Cost == nil || *known.Stores[0].Days[0].Cost != "5.0000" ||
		known.Metrics.CMV == nil || *known.Metrics.CMV != "25.0000" {
		t.Fatal("validated store cost lost")
	}
	exec("DELETE FROM store_day_coverage WHERE store_id=$1 AND business_date=$2::date + 1", id, second)
	if current := read(third, third.AddDate(0, 0, 1)); current.PreviousMetrics != nil || current.NetChange != nil {
		t.Fatal("compared with an incomplete previous period")
	}
}
