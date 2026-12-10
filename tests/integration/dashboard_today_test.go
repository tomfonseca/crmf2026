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

// assertDashboardToday exercises the D03 "Hoje" service against a real tenant
// schema with synthetic rows only. Store timezone, not UTC or the server, defines
// "today".
func assertDashboardToday(t *testing.T, ctx context.Context, admin *pgx.Conn, core, pa, pb *pgxpool.Pool, sessions *auth.Service, manager *tenancy.Manager, aID, bID, plan uuid.UUID) {
	t.Helper()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := admin.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	run := func(pool *pgxpool.Pool, q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	sp, am, nd, foreign := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	users := []uuid.UUID{}
	defer func() {
		for _, id := range users {
			_, _ = admin.Exec(context.Background(), "DELETE FROM auth.users WHERE id=$1", id)
		}
		for _, id := range []uuid.UUID{sp, am, nd, foreign} {
			_, _ = admin.Exec(context.Background(), "DELETE FROM core.stores WHERE id=$1", id)
		}
		_, _ = admin.Exec(context.Background(), "UPDATE core.plans SET modules=ARRAY['core'] WHERE id=$1", plan)
	}()
	exec("INSERT INTO core.stores(id,tenant_id,code,name,status,timezone,cnpj) VALUES($1,$2,'today-sp','Hoje Sao Paulo','active','America/Sao_Paulo','00000000000191'),($3,$2,'today-am','Hoje Manaus','active','America/Manaus','00000000000191'),($4,$2,'today-nd','Hoje sem dados','active','America/Sao_Paulo','00000000000191'),($5,$6,'today-fx','Foreign','active','America/Sao_Paulo','00000000000191')", sp, aID, am, nd, foreign, bID)
	actor := func(stores ...uuid.UUID) context.Context {
		t.Helper()
		id := uuid.New()
		users = append(users, id)
		exec("INSERT INTO auth.users(id,email,name,status)VALUES($1,$2,'Synthetic today actor','active')", id, id.String()+"@example.invalid")
		for _, s := range stores {
			exec("INSERT INTO auth.user_grants(id,user_id,role,tenant_id,store_id,seller_code)VALUES($1,$2,'store_manager',$3,$4,NULL)", uuid.New(), id, aID, s)
		}
		raw := make([]byte, 32)
		if _, err := rand.Read(raw); err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(raw)
		now := time.Now().UTC()
		exec("INSERT INTO auth.user_sessions(id,user_id,token_hash,realm,mfa_verified,last_seen_at,idle_expires_at,expires_at,created_at)VALUES($1,$2,$3,'tenant',true,$4,$5,$6,$4)", uuid.New(), id, digest[:], now, now.Add(15*time.Minute), now.Add(time.Hour))
		c, err := sessions.Authenticate(ctx, base64.RawURLEncoding.EncodeToString(raw), auth.Tenant)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	all, onlySP := actor(sp, am, nd), actor(sp)

	// Synthetic data. Local wall-clock times are given as UTC instants.
	// Wednesday 2026-12-09 in Sao Paulo (UTC-3); D-7 is Wednesday 2026-12-02.
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	n := 0
	sale := func(store uuid.UUID, receipt, when, day, net, status string) {
		t.Helper()
		n++
		run(pa, "INSERT INTO fact_sale_item(store_id,source_row_key,source_sale_key,business_date,sold_at,product_key,quantity,gross_amount,discount_amount,net_amount,status,source_batch_id) SELECT $1,$2,$3,$4::date,$5,product_key,1,$6::numeric,0,$6::numeric,$7,$8 FROM dim_product WHERE store_id=$1",
			store, "row-"+uuid.NewString(), receipt, day, at(when), net, status, uuid.New())
	}
	for _, s := range []uuid.UUID{sp, am} {
		run(pa, "INSERT INTO dim_product(store_id,source_product_id)VALUES($1,'synthetic')", s)
	}
	// Sao Paulo today: one receipt split in two items in hour 08, a cancelled item,
	// a sale at 23:10 local (02:10Z of the next UTC day) and a 23:50 sale of the day before.
	sale(sp, "R1", "2026-12-09T11:10:00Z", "2026-12-09", "40", "sold")
	sale(sp, "R1", "2026-12-09T11:50:00Z", "2026-12-09", "10", "sold")
	sale(sp, "R9", "2026-12-09T11:20:00Z", "2026-12-09", "1000", "cancelled")
	sale(sp, "R2", "2026-12-10T02:10:00Z", "2026-12-09", "30", "sold")
	sale(sp, "R0", "2026-12-09T02:50:00Z", "2026-12-08", "5", "sold")
	// Sao Paulo D-7: 08:15, 09:00 and 23:40 local; the last is after the 23:30 cut.
	sale(sp, "R10", "2026-12-02T11:15:00Z", "2026-12-02", "20", "sold")
	sale(sp, "R11", "2026-12-02T12:00:00Z", "2026-12-02", "30", "sold")
	sale(sp, "R12", "2026-12-03T02:40:00Z", "2026-12-02", "99", "sold")
	// Manaus (UTC-4): 21:05 local today; D-7 only partially covered.
	sale(am, "R20", "2026-12-10T01:05:00Z", "2026-12-09", "10", "sold")
	sale(am, "R21", "2026-12-02T12:00:00Z", "2026-12-02", "7", "sold")
	received := at("2026-12-10T02:25:00Z")
	asOf := at("2026-12-10T02:20:00Z")
	for _, s := range []uuid.UUID{sp, am} {
		run(pa, "INSERT INTO store_dataset_status(store_id,dataset,status,validation_status,last_received_at,last_processed_at)VALUES($1,'sales','processed','unvalidated',$2,$2)", s, received)
		run(pa, "INSERT INTO agg_store_day(store_id,business_date,gross_amount,discount_amount,net_amount,quantity,coupons,data_as_of)VALUES($1,'2026-12-09',1,0,1,1,1,$2)", s, asOf)
	}
	run(pa, "INSERT INTO store_day_coverage(store_id,business_date,coverage_from,coverage_until,status,source_row_count,source_batch_id)VALUES($1,'2026-12-09',$2,$3,'complete',3,$4)", sp, at("2026-12-09T03:00:00Z"), asOf, uuid.New())
	run(pa, "INSERT INTO store_day_coverage(store_id,business_date,coverage_from,coverage_until,status,source_row_count,source_batch_id)VALUES($1,'2026-12-02',$2,$3,'complete',3,$4)", sp, at("2026-12-02T03:00:00Z"), at("2026-12-03T03:00:00Z"), uuid.New())
	run(pa, "INSERT INTO store_day_coverage(store_id,business_date,coverage_from,coverage_until,status,source_row_count,source_batch_id)VALUES($1,'2026-12-02',$2,$3,'partial',1,$4)", am, at("2026-12-02T04:00:00Z"), at("2026-12-02T20:00:00Z"), uuid.New())
	// Another tenant's schema must never be visible.
	run(pb, "INSERT INTO dim_product(store_id,source_product_id)VALUES($1,'synthetic')", sp)
	run(pb, "INSERT INTO fact_sale_item(store_id,source_row_key,source_sale_key,business_date,sold_at,product_key,quantity,gross_amount,discount_amount,net_amount,status,source_batch_id) SELECT $1,'x','RX','2026-12-09',$2,product_key,1,777,0,777,'sold',$3 FROM dim_product WHERE store_id=$1", sp, at("2026-12-09T11:00:00Z"), uuid.New())

	clock := func(v string) func() time.Time { return func() time.Time { return at(v) } }
	svc := app.NewDashToday(core, manager)
	// Plan without the realtime module: same error the handler maps to 403.
	exec("UPDATE core.plans SET modules=ARRAY['core'] WHERE id=$1", plan)
	if _, err := svc.Read(all, uuid.Nil); !errors.Is(err, app.ErrModuleNotInPlan) {
		t.Fatal("realtime module guard", err)
	}
	exec("UPDATE core.plans SET modules=ARRAY['realtime'] WHERE id=$1", plan)
	if _, err := svc.Read(all, uuid.Nil); !errors.Is(err, app.ErrModuleNotInPlan) {
		t.Fatal("core module guard", err)
	}
	exec("UPDATE core.plans SET modules=ARRAY['core','realtime'] WHERE id=$1", plan)

	// 23:30 local in Sao Paulo, already 02:30 of the next day in UTC.
	late := svc.WithClock(clock("2026-12-10T02:30:00Z"))
	r, err := late.Read(all, uuid.Nil)
	if err != nil || len(r.Stores) != 3 || r.Network == nil || r.Realtime {
		t.Fatal("network read", err)
	}
	byID := map[uuid.UUID]app.DashTodayStore{}
	for _, s := range r.Stores {
		byID[s.ID] = s
	}
	s := byID[sp]
	if s.Today != "2026-12-09" || s.Previous != "2026-12-02" || s.PreviousCoverage != "complete" || s.Timezone != "America/Sao_Paulo" {
		t.Fatal("store local day", s.Today, s.Previous, s.PreviousCoverage)
	}
	k := s.KPIs
	// Distinct receipts (R1 has two items), cancelled and previous-day rows excluded.
	if *k.Net != "80.0000" || *k.Coupons != "2" || *k.Ticket != "40.0000" {
		t.Fatal("today KPIs", *k.Net, *k.Coupons, *k.Ticket)
	}
	// D-7 up to 23:30 local: R12 (23:40) is after the cut.
	if *k.PreviousNet != "50.0000" || *k.PreviousCoupons != "2" || *k.PreviousTicket != "25.0000" ||
		*k.NetChange != "60.0000" || *k.CouponsChange != "0.0000" || *k.TicketChange != "60.0000" {
		t.Fatal("D-7 comparison", *k.PreviousNet, *k.NetChange)
	}
	if k.LastSaleAt == nil || *k.LastSaleAt != "2026-12-10T02:10:00Z" {
		t.Fatal("last sale", k.LastSaleAt)
	}
	h := func(st app.DashTodayStore, hour int) app.DashTodayHour { return st.Hours[hour-app.DashTodayFirstHour] }
	if v := h(s, 8); *v.Net != "50.0000" || *v.PreviousNet != "20.0000" || v.InProgress {
		t.Fatal("hour 08", v)
	}
	if v := h(s, 9); *v.Net != "0.0000" || *v.PreviousNet != "30.0000" {
		t.Fatal("hour 09: delivered, empty and covered is a proven zero", v)
	}
	if s.OutsideWindowNet == nil || *s.OutsideWindowNet != "30.0000" {
		t.Fatal("23h sale reconciles through outside_window_net", s.OutsideWindowNet)
	}
	if s.Freshness.State != app.FreshnessOK || *s.Freshness.AgeSeconds != 300 || s.Freshness.LastReceivedAt == nil || s.Freshness.DataAsOf == nil || *s.Freshness.DataAsOf != "2026-12-10T02:20:00Z" {
		t.Fatal("freshness", s.Freshness)
	}
	// Manaus (UTC-4): same civil day, hour 21 holds the sale, D-7 only partial.
	m := byID[am]
	if m.Today != "2026-12-09" || *m.KPIs.Net != "10.0000" || m.PreviousCoverage != "partial" || m.KPIs.PreviousNet != nil || m.KPIs.NetChange != nil || h(m, 21).PreviousNet != nil {
		t.Fatal("partial D-7 must not compare", m.KPIs)
	}
	if v := h(m, 21); *v.Net != "10.0000" || v.InProgress {
		t.Fatal("manaus hour 21", v)
	}
	if !h(m, 22).InProgress || h(m, 22).Net != nil {
		t.Fatal("hour in progress without rows is null, not zero")
	}
	// A store that has delivered nothing: explicit empty states, no zeros.
	e := byID[nd]
	if e.Freshness.State != app.FreshnessNoData || e.KPIs.Net != nil || e.KPIs.Coupons != nil || e.KPIs.Ticket != nil || e.KPIs.LastSaleAt != nil || e.OutsideWindowNet != nil || e.PreviousCoverage != "none" {
		t.Fatal("empty store invented data", e.KPIs)
	}
	for _, x := range e.Hours {
		if x.Net != nil || x.PreviousNet != nil {
			t.Fatal("empty store hour invented", x)
		}
	}
	nw := r.Network
	if nw.StoresTotal != 3 || nw.StoresWithData != 2 || *nw.KPIs.Net != "90.0000" || *nw.KPIs.Coupons != "3" || nw.KPIs.NetChange != nil || nw.LastSale == nil || nw.LastSale.StoreID != sp {
		t.Fatal("network aggregate", nw.KPIs, nw.StoresWithData)
	}
	if *nw.Hours[8-app.DashTodayFirstHour].Net != "50.0000" {
		t.Fatal("network hour 08")
	}

	for _, hour := range nw.Hours {
		if hour.PreviousNet != nil {
			t.Fatal("partial network must not expose a comparison series")
		}
	}
	// Recent processing alone is not proof that an empty hour had no sales.
	run(pa, "UPDATE store_day_coverage SET status='partial' WHERE store_id=$1 AND business_date='2026-12-09'", sp)
	r, err = late.Read(onlySP, sp)
	if err != nil {
		t.Fatal(err)
	}
	if h(r.Stores[0], 9).Net != nil || r.Stores[0].KPIs.Net == nil {
		t.Fatal("partial coverage invented zero or discarded delivered sales")
	}

	// Midday 12:30 local: later rows are excluded, and the delivered data only
	// reaches 10:40 local, so hours past that are unknown (null), not zero.
	run(pa, "UPDATE agg_store_day SET data_as_of=$2 WHERE store_id=$1 AND business_date='2026-12-09'", sp, at("2026-12-09T13:40:00Z"))
	run(pa, "UPDATE store_day_coverage SET status='complete',coverage_until=$2 WHERE store_id=$1 AND business_date='2026-12-09'", sp, at("2026-12-09T13:40:00Z"))
	r, err = svc.WithClock(clock("2026-12-09T15:30:00Z")).Read(onlySP, sp)
	if err != nil {
		t.Fatal(err)
	}
	s, k = r.Stores[0], r.Stores[0].KPIs
	if *k.Net != "50.0000" || *k.Coupons != "1" || *k.PreviousNet != "50.0000" || *k.PreviousCoupons != "2" || *k.NetChange != "0.0000" || *k.CouponsChange != "-50.0000" || *k.LastSaleAt != "2026-12-09T11:50:00Z" {
		t.Fatal("midday KPIs (future rows must be excluded)", *k.Net, *k.Coupons, *k.PreviousNet)
	}
	if s.OutsideWindowNet != nil {
		t.Fatal("future row counted outside window")
	}
	if v := h(s, 9); v.Net == nil || *v.Net != "0.0000" {
		t.Fatal("hour 09 delivered", v)
	}
	if v := h(s, 10); v.Net != nil {
		t.Fatal("hour 10 not fully delivered must be null", v)
	}
	if v := h(s, 12); !v.InProgress || v.Net != nil || *v.PreviousNet != "0.0000" {
		t.Fatal("hour 12 in progress", v)
	}
	if v := h(s, 13); v.Net != nil || v.InProgress {
		t.Fatal("future hour", v)
	}

	// Scope: a foreign or ungranted store is hidden; the list is limited to grants.
	if _, err = late.Read(all, foreign); !errors.Is(err, auth.ErrStoreNotFound) {
		t.Fatal("foreign store", err)
	}
	if _, err = late.Read(onlySP, am); !errors.Is(err, auth.ErrStoreNotFound) {
		t.Fatal("ungranted store", err)
	}
	r, err = late.Read(onlySP, sp)
	if err != nil || len(r.Stores) != 1 || r.Network != nil || r.Stores[0].ID != sp {
		t.Fatal("single store read", err)
	}
	r, err = late.Read(onlySP, uuid.Nil)
	if err != nil || len(r.Stores) != 1 || r.Network == nil || r.Network.StoresTotal != 1 {
		t.Fatal("scope leaked other stores", err)
	}
	// Anonymous callers never reach the data.
	if _, err = late.Read(context.Background(), uuid.Nil); !errors.Is(err, auth.ErrForbidden) {
		t.Fatal("anonymous", err)
	}
}
