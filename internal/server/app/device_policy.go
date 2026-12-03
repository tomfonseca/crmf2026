package app

import (
	"context"
	"errors"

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
	interval := limits.SyncIntervalSeconds()
	return &interval, nil
}
