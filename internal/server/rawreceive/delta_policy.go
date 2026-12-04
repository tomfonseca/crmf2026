package rawreceive

import (
	"context"
	"errors"
	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/server/app"
	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/jackc/pgx/v5"
)

func deltaWindow(a batchmeta.Announcement, historyFrom, today string) bool {
	return a.WindowFrom >= historyFrom && ((a.Version == 2 && a.Mode == "delta" && a.WindowTo <= today) || (a.Version == 3 && a.Mode == "snapshot" && a.Track == "cold"))
}

// Delta admission deliberately ignores the separately pinned v1 capture window.
// HistoryFrom and today both use the PostgreSQL clock and Sao Paulo civil days.
func (s *Service) deltaPolicy(ctx context.Context, tx pgx.Tx, p deviceauth.Principal, a batchmeta.Announcement) error {
	if a.Mode != "delta" && (a.Version != 3 || a.Mode != "snapshot") {
		return ErrInvalid
	}
	limits, e := app.LockDevicePairingPolicy(ctx, tx, p.TenantID())
	if errors.Is(e, app.ErrStoreNetworkUnavailable) {
		return ErrDenied
	}
	if e != nil {
		return ErrUncertain
	}
	if limits.RequireModule("core") != nil {
		return ErrDenied
	}
	policy, e := app.DevicePolicy(ctx, tx, p.TenantID())
	if e != nil {
		return ErrUncertain
	}
	if policy == nil {
		return ErrDenied
	}
	var subscription, store, zone, today string
	var bound bool
	e = tx.QueryRow(ctx, `SELECT sub.status,st.status,st.timezone,
 (clock_timestamp() AT TIME ZONE 'America/Sao_Paulo')::date::text,
 EXISTS(SELECT 1 FROM core.device_enrollments WHERE id=$3 AND tenant_id=$1 AND store_id=$2 AND status='paired' AND source_store>0)
 FROM core.subscriptions sub JOIN core.stores st ON st.tenant_id=sub.tenant_id WHERE sub.tenant_id=$1 AND st.id=$2`, p.TenantID(), p.StoreID(), p.DeviceID()).Scan(&subscription, &store, &zone, &today, &bound)
	if e != nil {
		return ErrUncertain
	}
	if (subscription != "active" && subscription != "trialing") || store != "active" || zone != "America/Sao_Paulo" || !bound || !deltaWindow(a, policy.HistoryFrom, today) || a.ConnectorVersion != s.connector || a.Size > MaxBytes {
		return ErrDenied
	}
	return nil
}
