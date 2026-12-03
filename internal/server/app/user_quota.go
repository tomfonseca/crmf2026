package app

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/crmf/crmf/internal/server/auth"
	"github.com/crmf/crmf/internal/server/db/control"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// InvitationUserQuota runs on the same auth-role transaction after the narrow
// admission lock. It reuses the complete effective-policy parser through a
// read-only projection capability, without access to commercial tables.
func InvitationUserQuota(ctx context.Context, tx pgx.Tx) (int, bool, error) {
	principal, ok := auth.Principal(ctx)
	if !ok || principal.Realm() != auth.Tenant || principal.TenantID() == uuid.Nil {
		return 0, false, auth.ErrForbidden
	}
	return FirstAdminUserQuota(ctx, tx, principal.TenantID())
}

// FirstAdminUserQuota accepts a target ONLY from authenticated platform admission.
// The auth module validates authority and takes the tenant admission lock first.
func FirstAdminUserQuota(ctx context.Context, tx pgx.Tx, tenant uuid.UUID) (int, bool, error) {
	if tenant == uuid.Nil {
		return 0, false, auth.ErrForbidden
	}
	data, err := control.New(tx).UserAdmissionPolicy(ctx, pgtype.UUID{Bytes: tenant, Valid: true})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, auth.ErrSuspended
	}
	if err != nil {
		return 0, false, ErrPlanUnavailable
	}
	var row struct {
		TenantStatus        string          `json:"tenant_status"`
		SubscriptionStatus  string          `json:"subscription_status"`
		SyncIntervalSeconds int32           `json:"sync_interval_seconds"`
		MaxStores           *int32          `json:"max_stores"`
		MaxUsers            *int32          `json:"max_users"`
		HistoryMonths       int32           `json:"history_months"`
		Modules             []string        `json:"modules"`
		Overrides           json.RawMessage `json:"overrides"`
	}
	if json.Unmarshal(data, &row) != nil {
		return 0, false, ErrPlanUnavailable
	}
	if row.TenantStatus != "active" && row.TenantStatus != "trial" {
		return 0, false, auth.ErrSuspended
	}
	switch row.SubscriptionStatus {
	case "active", "trialing", "past_due":
	default:
		return 0, false, auth.ErrSuspended
	}
	var stores, users pgtype.Int4
	if row.MaxStores != nil {
		stores = pgtype.Int4{Int32: *row.MaxStores, Valid: true}
	}
	if row.MaxUsers != nil {
		users = pgtype.Int4{Int32: *row.MaxUsers, Valid: true}
	}
	limits, err := calculateLimits(control.TenantPlanRow{
		TenantStatus: row.TenantStatus, SubscriptionStatus: row.SubscriptionStatus,
		SyncIntervalSeconds: row.SyncIntervalSeconds, MaxStores: stores, MaxUsers: users,
		HistoryMonths: row.HistoryMonths, Modules: row.Modules, Overrides: row.Overrides,
	})
	if err != nil {
		return 0, false, err
	}
	n, bounded := limits.MaxUsers()
	return n, bounded, nil
}
