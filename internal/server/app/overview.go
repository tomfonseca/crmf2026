package app

import (
	"context"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/crmf/crmf/internal/server/auth"
	"github.com/crmf/crmf/internal/server/db/control"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type OverviewMetrics struct {
	NetSales       *string `json:"net_sales"`
	Coupons        *string `json:"coupons"`
	Ticket         *string `json:"ticket"`
	ItemsPerCoupon *string `json:"items_per_coupon"`
}
type OverviewTotals struct {
	OverviewMetrics
	Previous *OverviewMetrics `json:"prev"`
}
type OverviewDay struct {
	Day              string  `json:"day"`
	NetSales         *string `json:"net_sales"`
	PreviousNetSales *string `json:"prev_net_sales"`
	Coverage         string  `json:"coverage"`
	StoresWithData   int     `json:"stores_with_data"`
}
type OverviewStore struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Locality *string   `json:"locality"`
	Timezone string    `json:"timezone"`
	Today    string    `json:"today"`
	From     string    `json:"from"`
	To       string    `json:"to"`
	OverviewTotals
	Changes   *OverviewMetrics `json:"changes"`
	SyncState string           `json:"sync_state"`
	Coverage  string           `json:"coverage"`
	Margin    *string          `json:"margin"`
}
type Overview struct {
	From           string            `json:"from"`
	To             string            `json:"to"`
	HistoryFrom    string            `json:"history_from"`
	AsOf           string            `json:"as_of"`
	DataThrough    *string           `json:"data_through"`
	StoresTotal    int               `json:"stores_total"`
	StoresOK       int               `json:"stores_ok"`
	StoresWithData int               `json:"stores_with_data"`
	Coverage       string            `json:"coverage"`
	Totals         OverviewTotals    `json:"totals"`
	Changes        *OverviewMetrics  `json:"changes"`
	Daily          []OverviewDay     `json:"daily"`
	StoreOptions   []DashStoreOption `json:"store_options"`
	Stores         []OverviewStore   `json:"stores"`
	CompleteDays   int               `json:"complete_days"`
	BestDay        *OverviewDay      `json:"best_day"`
	AverageDay     *string           `json:"average_day"`
	Categories     *string           `json:"categories"`
	Margin         *string           `json:"margin"`
	CMV            *string           `json:"cmv"`
	Actions        *string           `json:"actions"`
}
type OverviewSyncReader interface {
	ReadOverviewSync(context.Context, []uuid.UUID, time.Time, int) (map[uuid.UUID]string, error)
}
type OverviewService struct {
	control control.DBTX
	pools   TenantPools
	sync    OverviewSyncReader
	now     func() time.Time
}

func NewOverview(db control.DBTX, pools TenantPools, sync OverviewSyncReader) *OverviewService {
	return &OverviewService{db, pools, sync, time.Now}
}
func (s *OverviewService) WithClock(now func() time.Time) *OverviewService {
	c := *s
	c.now = now
	return &c
}
func requireOverview(ctx context.Context) error {
	p, ok := auth.Principal(ctx)
	if !ok || p.Realm() != auth.Tenant {
		return auth.ErrForbidden
	}
	for _, g := range p.Grants() {
		if g.Role == "network_admin" || g.Role == "store_manager" {
			return nil
		}
	}
	return auth.ErrForbidden
}

// An employee grant on another store does not grant aggregate access there.
func overviewStoreIDs(ctx context.Context) []uuid.UUID {
	p, _ := auth.Principal(ctx)
	for _, g := range p.Grants() {
		if g.Role == "network_admin" {
			return p.StoreIDs()
		}
	}
	ids := []uuid.UUID{}
	for _, g := range p.Grants() {
		if g.Role == "store_manager" && p.RequireStore(g.StoreID) == nil && !slices.Contains(ids, g.StoreID) {
			ids = append(ids, g.StoreID)
		}
	}
	return ids
}
func ParseOverviewDates(from, to string) error {
	if _, _, e := ParseDashboardDates(from, to); e != nil {
		return e
	}
	if from[:7] != to[:7] {
		return ErrDashboardFilter
	}
	return nil
}

type overviewInput struct {
	store    DashStore
	previous []DashDay
	locality *string
	sync     string
}

func (s *OverviewService) Read(ctx context.Context, from, to string, selected []uuid.UUID) (Overview, error) {
	if e := requireOverview(ctx); e != nil {
		return Overview{}, e
	}
	if e := ParseOverviewDates(from, to); e != nil {
		return Overview{}, e
	}
	p, _ := auth.Principal(ctx)
	permitted := overviewStoreIDs(ctx)
	seen := map[uuid.UUID]bool{}
	for _, id := range selected {
		if id == uuid.Nil || seen[id] {
			return Overview{}, ErrDashboardFilter
		}
		seen[id] = true
		if !slices.Contains(permitted, id) {
			return Overview{}, auth.ErrStoreNotFound
		}
	}
	limits, e := EffectiveLimits(ctx, s.control)
	if e != nil {
		return Overview{}, e
	}
	if e = limits.RequireModule("core"); e != nil {
		return Overview{}, e
	}
	if s.pools == nil || s.sync == nil {
		return Overview{}, ErrPlanUnavailable
	}
	pool, e := s.pools.Pool(ctx)
	if e != nil {
		return Overview{}, e
	}
	now := s.now()
	history, e := historyFrom(now, limits.HistoryMonths())
	if e != nil {
		return Overview{}, ErrPlanUnavailable
	}
	rows, e := s.control.Query(ctx, `SELECT id,name,timezone,NULLIF(city,'') FROM core.stores WHERE tenant_id=$1 AND id=ANY($2::uuid[]) AND status='active' ORDER BY id LIMIT 101`, p.TenantID(), permitted)
	if e != nil {
		return Overview{}, ErrPlanUnavailable
	}
	inputs := []overviewInput{}
	options := []DashStoreOption{}
	for rows.Next() {
		var id uuid.UUID
		var name, zone string
		var locality *string
		if e = rows.Scan(&id, &name, &zone, &locality); e != nil {
			break
		}
		loc, err := time.LoadLocation(zone)
		if err != nil || zone == "" || zone == "Local" {
			e = ErrPlanUnavailable
			break
		}
		today := now.In(loc).Format(time.DateOnly)
		options = append(options, DashStoreOption{ID: id, Name: name, Timezone: zone, Today: today})
		if len(selected) > 0 && !seen[id] {
			continue
		}
		inputs = append(inputs, overviewInput{store: DashStore{ID: id, Name: name, Timezone: zone, Today: today, From: max(from, history), To: min(to, today)}, locality: locality})
	}
	if e == nil {
		e = rows.Err()
	}
	rows.Close()
	if e != nil || len(options) > 100 {
		return Overview{}, ErrPlanUnavailable
	}
	if len(selected) > 0 && len(inputs) != len(selected) {
		return Overview{}, auth.ErrStoreNotFound
	}
	ids := make([]uuid.UUID, 0, len(inputs))
	for _, in := range inputs {
		ids = append(ids, in.store.ID)
	}
	states, e := s.sync.ReadOverviewSync(ctx, ids, now, limits.SyncIntervalSeconds())
	if e != nil {
		return Overview{}, ErrPlanUnavailable
	}
	tx, e := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return Overview{}, e
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for i := range inputs {
		in := &inputs[i]
		in.sync = states[in.store.ID]
		if in.sync == "" {
			return Overview{}, ErrPlanUnavailable
		}
		if in.store.From > in.store.To {
			continue
		}
		in.store.Days, e = readStorePeriodTx(ctx, tx, in.store.ID, in.store.From, in.store.To)
		if e != nil {
			return Overview{}, ErrPlanUnavailable
		}
		pf, pt, ok := previousPeriod(in.store.From, in.store.To)
		if ok && pf >= history {
			in.previous, e = readStorePeriodTx(ctx, tx, in.store.ID, pf, pt)
			if e != nil {
				return Overview{}, ErrPlanUnavailable
			}
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return Overview{}, e
	}
	out := buildOverview(from, to, inputs)
	out.HistoryFrom = history
	out.AsOf = now.UTC().Format(time.RFC3339)
	out.StoreOptions = options
	return out, nil
}
func overviewMetrics(stores []DashStore) OverviewMetrics {
	m := storePeriodMetrics(stores)
	return OverviewMetrics{m.Net, m.Coupons, m.Ticket, m.UnitsPerCoupon}
}
func overviewChanges(cur, prev OverviewMetrics) *OverviewMetrics {
	return &OverviewMetrics{pctChange(cur.NetSales, prev.NetSales), pctChange(cur.Coupons, prev.Coupons), pctChange(cur.Ticket, prev.Ticket), pctChange(cur.ItemsPerCoupon, prev.ItemsPerCoupon)}
}
func overviewCoverage(stores []DashStore) string {
	if len(stores) == 0 {
		return "none"
	}
	complete, have := true, false
	for _, s := range stores {
		if len(s.Days) == 0 {
			complete = false
		}
		for _, d := range s.Days {
			complete = complete && d.Coverage == "complete"
			have = have || d.Net != nil
		}
	}
	if complete {
		return "complete"
	}
	if have {
		return "partial"
	}
	return "none"
}
func buildOverview(from, to string, inputs []overviewInput) Overview {
	out := Overview{From: from, To: to, Daily: []OverviewDay{}, Stores: []OverviewStore{}, StoreOptions: []DashStoreOption{}, StoresTotal: len(inputs)}
	current, previous := []DashStore{}, []DashStore{}
	allCompare := len(inputs) > 0
	for _, in := range inputs {
		cur := in.store
		prior := cur
		prior.Days = in.previous
		m, p := overviewMetrics([]DashStore{cur}), overviewMetrics([]DashStore{prior})
		cov := overviewCoverage([]DashStore{cur})
		row := OverviewStore{ID: cur.ID, Name: cur.Name, Timezone: cur.Timezone, Today: cur.Today, From: cur.From, To: cur.To, Locality: in.locality, OverviewTotals: OverviewTotals{OverviewMetrics: m}, Coverage: cov, SyncState: in.sync}
		comparable := cov == "complete" && overviewCoverage([]DashStore{prior}) == "complete" && len(cur.Days) == len(prior.Days) && m.NetSales != nil && p.NetSales != nil
		if comparable {
			row.Previous = &p
			row.Changes = overviewChanges(m, p)
		} else {
			allCompare = false
		}
		if m.NetSales != nil {
			out.StoresWithData++
		}
		if in.sync == "ok" {
			out.StoresOK++
		}
		var latest *string
		for _, d := range cur.Days {
			if d.Net != nil && d.DataAsOf != "" && (latest == nil || earlierStamp(*latest, d.DataAsOf)) {
				v := d.DataAsOf
				latest = &v
			}
		}
		if latest != nil && (out.DataThrough == nil || earlierStamp(*latest, *out.DataThrough)) {
			out.DataThrough = latest
		}
		out.Stores = append(out.Stores, row)
		current = append(current, cur)
		previous = append(previous, prior)
	}
	out.Coverage = overviewCoverage(current)
	out.Totals.OverviewMetrics = overviewMetrics(current)
	if allCompare {
		p := overviewMetrics(previous)
		out.Totals.Previous = &p
		out.Changes = overviewChanges(out.Totals.OverviewMetrics, p)
	}
	f, _ := time.Parse(time.DateOnly, from)
	t, _ := time.Parse(time.DateOnly, to)
	var completeSum *string
	for day := f; !day.After(t); day = day.AddDate(0, 0, 1) {
		ds := day.Format(time.DateOnly)
		cs, ps := []DashStore{}, []DashStore{}
		comparable := len(inputs) > 0
		for _, in := range inputs {
			c := in.store
			c.Days = nil
			for _, d := range in.store.Days {
				if d.Date == ds {
					c.Days = []DashDay{d}
					break
				}
			}
			p := in.store
			p.Days = nil
			pf, _, ok := previousPeriod(ds, ds)
			if ok {
				for _, d := range in.previous {
					if d.Date == pf {
						p.Days = []DashDay{d}
						break
					}
				}
			}
			cs = append(cs, c)
			ps = append(ps, p)
			comparable = comparable && overviewCoverage([]DashStore{c}) == "complete" && overviewCoverage([]DashStore{p}) == "complete"
		}
		m := overviewMetrics(cs)
		d := OverviewDay{Day: ds, NetSales: m.NetSales, Coverage: overviewCoverage(cs)}
		for _, s := range cs {
			if len(s.Days) > 0 && s.Days[0].Net != nil {
				d.StoresWithData++
			}
		}
		if comparable && d.StoresWithData == len(inputs) {
			d.PreviousNetSales = overviewMetrics(ps).NetSales
		}
		if d.Coverage == "complete" && d.NetSales != nil && d.StoresWithData == len(inputs) {
			out.CompleteDays++
			if completeSum == nil {
				v := *d.NetSales
				completeSum = &v
			} else {
				v := decimal(exact(*completeSum).Add(exact(*completeSum), exact(*d.NetSales)))
				completeSum = v
			}
			if out.BestDay == nil || exact(*d.NetSales).Cmp(exact(*out.BestDay.NetSales)) > 0 {
				copy := d
				out.BestDay = &copy
			}
		}
		out.Daily = append(out.Daily, d)
	}
	if out.CompleteDays > 0 {
		n := strconv.Itoa(out.CompleteDays)
		out.AverageDay = quotient(completeSum, &n, false)
	}
	sort.SliceStable(out.Stores, func(i, j int) bool {
		a, b := out.Stores[i].NetSales, out.Stores[j].NetSales
		if a == nil {
			return false
		}
		if b == nil {
			return true
		}
		return exact(*a).Cmp(exact(*b)) > 0
	})
	return out
}
func earlierStamp(a, b string) bool {
	x, e := time.Parse(time.RFC3339Nano, a)
	y, f := time.Parse(time.RFC3339Nano, b)
	return e == nil && f == nil && x.Before(y)
}
