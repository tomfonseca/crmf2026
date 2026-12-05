package app

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/crmf/crmf/internal/server/auth"
	"github.com/crmf/crmf/internal/server/db/control"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrDashboardFilter = errors.New("invalid dashboard filter")

type TenantPools interface {
	Pool(context.Context) (*pgxpool.Pool, error)
}
type Dashboard struct {
	control control.DBTX
	pools   TenantPools
}

func NewDashboard(db control.DBTX, pools TenantPools) *Dashboard {
	return &Dashboard{control: db, pools: pools}
}

type DashDay struct {
	Gross         *string `json:"gross"`
	Discount      *string `json:"discount"`
	CoverageFrom  string  `json:"coverage_from"`
	CoverageUntil string  `json:"coverage_until"`
	Date          string  `json:"date"`
	Coverage      string  `json:"coverage"`
	DataAsOf      string  `json:"data_as_of"`
	StoreNet      *string `json:"store_net"`
	StoreCoupons  *string `json:"store_coupons"`
	Net           *string `json:"net"`
	Quantity      *string `json:"quantity"`
	Coupons       *string `json:"coupons"`
	Cost          *string `json:"cost"`
}
type DashGroup struct {
	GroupKey *string `json:"group_key"`
	Label    *string `json:"label"`
	Net      string  `json:"net"`
	Quantity string  `json:"quantity"`
	DataAsOf string  `json:"data_as_of"`
}
type DashTarget struct {
	From       string  `json:"from"`
	To         string  `json:"to"`
	Amount     string  `json:"amount"`
	Validation string  `json:"validation"`
	GroupKey   *string `json:"group_key,omitempty"`
}
type DashSnapshot struct {
	SalesState      *string      `json:"sales_state"`
	SalesValidation *string      `json:"sales_validation"`
	Days            []DashDay    `json:"days"`
	Groups          []DashGroup  `json:"groups"`
	Targets         []DashTarget `json:"targets"`
	GroupTargets    []DashTarget `json:"group_targets"`
}
type DashStore struct {
	Today        string    `json:"today"`
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	Timezone     string    `json:"timezone"`
	From         string    `json:"from"`
	To           string    `json:"to"`
	SellerLinked bool      `json:"seller_linked"`
	Status       string    `json:"status"`
	DashSnapshot
}
type DashStoreOption struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Timezone string    `json:"timezone"`
	Today    string    `json:"today"`
}
type DashReport struct {
	PersonalUnavailableReason string            `json:"personal_unavailable_reason,omitempty"`
	PreviousMetrics           *DashMetrics      `json:"previous_metrics,omitempty"`
	NetChange                 *string           `json:"net_change,omitempty"`
	MetricBasis               string            `json:"metric_basis,omitempty"`
	StoreOptions              []DashStoreOption `json:"store_options"`
	Metrics                   DashMetrics       `json:"metrics"`
	Series                    []DashMonth       `json:"series"`
	Goals                     []DashGoal        `json:"goals"`
	ExportAllowed             bool              `json:"export_allowed"`
	UserID                    uuid.UUID         `json:"user_id"`
	From                      string            `json:"from"`
	To                        string            `json:"to"`
	ProjectionStatus          string            `json:"projection_status"`
	Stores                    []DashStore       `json:"stores"`
}

func ParseDashboardDates(from, to string) (time.Time, time.Time, error) {
	f, e := time.Parse("2006-01-02", from)
	if e != nil || f.Format("2006-01-02") != from || f.Year() < 2000 || f.Year() > 2100 {
		return time.Time{}, time.Time{}, ErrDashboardFilter
	}
	t, e := time.Parse("2006-01-02", to)
	if e != nil || t.Format("2006-01-02") != to || t.Before(f) || t.Sub(f) > 365*24*time.Hour || t.Year() > 2100 {
		return time.Time{}, time.Time{}, ErrDashboardFilter
	}
	return f, t, nil
}
func historyStart(now time.Time, months int) string {
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).AddDate(0, -months, 0)
	day := min(now.Day(), time.Date(first.Year(), first.Month()+1, 0, 0, 0, 0, 0, first.Location()).Day())
	return time.Date(first.Year(), first.Month(), day, 0, 0, 0, 0, first.Location()).Format("2006-01-02")
}
func (d *Dashboard) Read(ctx context.Context, from, to string, selected uuid.UUID) (DashReport, error) {
	scope, ok := auth.Principal(ctx)
	if !ok || scope.Realm() != auth.Tenant {
		return DashReport{}, auth.ErrForbidden
	}
	if _, _, err := ParseDashboardDates(from, to); err != nil {
		return DashReport{}, err
	}
	if selected != uuid.Nil && scope.RequireStore(selected) != nil {
		return DashReport{}, auth.ErrStoreNotFound
	}
	limits, err := EffectiveLimits(ctx, d.control)
	if err != nil {
		return DashReport{}, err
	}
	if err = limits.RequireModule("core"); err != nil {
		return DashReport{}, err
	}
	if d.pools == nil {
		return DashReport{}, ErrPlanUnavailable
	}
	// Policy/readiness and connection checks happen before reporting empty data.
	pool, err := d.pools.Pool(ctx)
	if err != nil {
		return DashReport{}, err
	}
	allowed := make([]pgtype.UUID, 0, len(scope.StoreIDs()))
	for _, id := range scope.StoreIDs() {
		allowed = append(allowed, pgtype.UUID{Bytes: id, Valid: true})
	}
	rows, err := control.New(d.control).DashboardStores(ctx, control.DashboardStoresParams{TenantID: pgtype.UUID{Bytes: scope.TenantID(), Valid: true}, StoreIds: allowed})
	if err != nil {
		return DashReport{}, ErrPlanUnavailable
	}
	if len(rows) > 100 {
		return DashReport{}, ErrPlanUnavailable
	}
	report := DashReport{MetricBasis: "store", PersonalUnavailableReason: "Vendedor ainda não vem do ERP", ExportAllowed: limits.RequireModule("export") == nil, UserID: scope.UserID(), From: from, To: to, ProjectionStatus: "unvalidated", Stores: []DashStore{}, StoreOptions: []DashStoreOption{}}
	previousStores := []DashStore{}
	compareMonth := from[:7] == to[:7]
	for _, r := range rows {
		id := uuid.UUID(r.ID.Bytes)
		if !slices.Contains(scope.StoreIDs(), id) {
			continue
		}
		loc, e := time.LoadLocation(r.Timezone)
		if e != nil || r.Timezone == "" || r.Timezone == "Local" {
			return DashReport{}, ErrPlanUnavailable
		}
		now := time.Now().In(loc)
		report.StoreOptions = append(report.StoreOptions, DashStoreOption{ID: id, Name: r.Name, Timezone: r.Timezone, Today: now.Format("2006-01-02")})
		if selected != uuid.Nil && id != selected {
			continue
		}
		history := historyStart(now, limits.HistoryMonths())
		item := DashStore{Today: now.Format("2006-01-02"), ID: id, Name: r.Name, Timezone: r.Timezone, From: max(from, history), To: min(to, now.Format("2006-01-02")), Status: "not_received", DashSnapshot: DashSnapshot{Days: []DashDay{}, Groups: []DashGroup{}, Targets: []DashTarget{}, GroupTargets: []DashTarget{}}}
		if item.From <= item.To {
			item.Days, e = ReadStorePeriod(ctx, pool, id, item.From, item.To)
			if e != nil {
				return DashReport{}, ErrPlanUnavailable
			}
		}
		item.Status = storeCoverage(item.Days)
		if compareMonth && item.From <= item.To {
			previous := item
			previousFrom, previousTo, comparable := previousPeriod(item.From, item.To)
			// Never compare against a previous interval truncated by the plan.
			if comparable && previousFrom >= history {
				previous.From, previous.To = previousFrom, previousTo
				previous.Days, e = ReadStorePeriod(ctx, pool, id, previous.From, previous.To)
				if e != nil {
					return DashReport{}, ErrPlanUnavailable
				}
				previous.Status = storeCoverage(previous.Days)
				previousStores = append(previousStores, previous)
			}
		}
		report.Stores = append(report.Stores, item)
	}
	if selected != uuid.Nil && len(report.Stores) == 0 {
		return DashReport{}, auth.ErrStoreNotFound
	}
	populateDashReport(&report)
	prior := storePeriodMetrics(previousStores)
	if len(previousStores) == len(report.Stores) && prior.Status == "complete" {
		report.PreviousMetrics = &prior
		if report.Metrics.Net != nil && prior.Net != nil {
			change := exact(*report.Metrics.Net)
			change.Sub(change, exact(*prior.Net))
			report.NetChange = quotient(decimal(change), prior.Net, true)
		}
	}
	return report, nil
}
