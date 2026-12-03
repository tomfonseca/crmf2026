package app

import (
	"context"
	"errors"
	"time"

	"github.com/crmf/crmf/internal/server/db/control"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// LockDevicePairingPolicy reuses the complete live plan/override parser and lock
// order. The tenant MUST have been resolved from the pairing row, not HTTP input.
// This checks pairing eligibility only; it neither creates a human principal nor
// defines suspended-tenant heartbeat/batch grace policy.
func LockDevicePairingPolicy(ctx context.Context, tx pgx.Tx, tenant uuid.UUID) (Limits, error) {
	return lockStorePolicy(ctx, tx, tenant)
}

// DeviceConfiguredInterval reports configuration ONLY, including during billing
// suspension. Caller must already hold a live WithSession binding/tenant lock.
// It is not eligibility or authorization to capture/upload. A missing plan is
// unknown (nil), not zero or a default. Invalid overrides remain an error.
func DeviceConfiguredInterval(ctx context.Context, tx pgx.Tx, tenant uuid.UUID) (*int, error) {
	limits, e := deviceLimits(ctx, tx, tenant)
	if e != nil || limits == nil {
		return nil, e
	}
	interval := limits.SyncIntervalSeconds()
	return &interval, nil
}

// DevicePolicySnapshot is effective configuration, never capture admission.
// The name differs from DevicePolicy because Go shares type/function names.
type DevicePolicySnapshot struct {
	IntervalSeconds int
	HistoryFrom     string
	Realtime        bool
}

// DevicePolicy uses the PostgreSQL clock, not the API host clock. The caller
// must hold the same live binding/tenant lock as DeviceConfiguredInterval.
// Missing plans remain unknown, including during billing suspension.
func DevicePolicy(ctx context.Context, tx pgx.Tx, tenant uuid.UUID) (*DevicePolicySnapshot, error) {
	limits, e := deviceLimits(ctx, tx, tenant)
	if e != nil || limits == nil {
		return nil, e
	}
	var now time.Time
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
		return nil, ErrPlanUnavailable
	}
	from, e := historyFrom(now, limits.HistoryMonths())
	if e != nil {
		return nil, ErrPlanUnavailable
	}
	return &DevicePolicySnapshot{IntervalSeconds: limits.SyncIntervalSeconds(), HistoryFrom: from, Realtime: limits.RequireModule("realtime") == nil}, nil
}

// DeviceDeltaCaptureAuthorized evaluates live delta eligibility under the caller's
// WithSession binding/tenant lock. IDs must come from that session, not HTTP.
// Keep this separate from observation policy: suspended devices can still report
// presence. No past_due grace or implicit ERP store binding is invented here.
func DeviceDeltaCaptureAuthorized(ctx context.Context, tx pgx.Tx, tenant, store, device uuid.UUID) (bool, error) {
	limits, e := deviceLimits(ctx, tx, tenant)
	if e != nil || limits == nil {
		return false, e
	}
	if limits.RequireModule("core") != nil {
		return false, nil
	}
	var allowed bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(
 SELECT 1 FROM core.tenants t
 JOIN core.tenant_provisioning provision ON provision.tenant_id=t.id
 JOIN core.subscriptions sub ON sub.tenant_id=t.id
 JOIN core.stores st ON st.tenant_id=t.id
 JOIN core.device_enrollments enrollment ON enrollment.tenant_id=t.id AND enrollment.store_id=st.id
 WHERE t.id=$1 AND st.id=$2 AND enrollment.id=$3
 AND t.status IN ('trial','active') AND t.schema_version>=4 AND provision.state='ready'
 AND sub.status IN ('trialing','active') AND st.status='active' AND st.timezone='America/Sao_Paulo'
 AND enrollment.status='paired' AND enrollment.source_store>0
 )`, tenant, store, device).Scan(&allowed)
	if e != nil {
		return false, ErrPlanUnavailable
	}
	return allowed, nil
}

func historyFrom(now time.Time, months int) (string, error) {
	// app embeds time/tzdata, so Windows hosts do not need a zoneinfo install.
	zone, e := time.LoadLocation("America/Sao_Paulo")
	if e != nil {
		return "", e
	}
	local := now.In(zone)
	// Normalize to day one BEFORE subtracting months: Go's AddDate on the
	// 29th/30th/31st can otherwise overflow into the wrong resulting month.
	return time.Date(local.Year(), local.Month()-time.Month(months), 1, 0, 0, 0, 0, zone).Format(time.DateOnly), nil
}

func deviceLimits(ctx context.Context, tx pgx.Tx, tenant uuid.UUID) (*Limits, error) {
	if tx == nil || tenant == uuid.Nil {
		return nil, ErrPlanUnavailable
	}
	row, e := control.New(tx).TenantPlan(ctx, pgtype.UUID{Bytes: tenant, Valid: true})
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, ErrPlanUnavailable
	}
	limits, e := calculateLimits(row)
	if e != nil {
		return nil, e
	}
	return &limits, nil
}
