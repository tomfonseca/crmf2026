package app

import (
	"context"
	"slices"
	"time"

	"github.com/crmf/crmf/internal/server/auth"
	"github.com/crmf/crmf/internal/server/db/control"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// Tenant projection of the same central evidence/priority used by the QG. It
// exposes only a state, never device IDs, errors, raw manifests or other stores.
func (s *StoreCatalog) ReadOverviewSync(ctx context.Context, ids []uuid.UUID, now time.Time, interval int) (map[uuid.UUID]string, error) {
	if e := requireOverview(ctx); e != nil {
		return nil, e
	}
	p, _ := auth.Principal(ctx)
	permitted := overviewStoreIDs(ctx)
	out := map[uuid.UUID]string{}
	allowed := make([]pgtype.UUID, 0, len(ids))
	for _, id := range ids {
		if !slices.Contains(permitted, id) {
			return nil, auth.ErrStoreNotFound
		}
		allowed = append(allowed, planUUID(id))
		out[id] = "none"
	}
	if len(ids) == 0 {
		return out, nil
	}
	rows, e := control.New(s.pool).HQDeviceOverview(ctx, planUUID(p.TenantID()))
	if e != nil {
		return nil, e
	}
	evidence, e := s.syncEvidence(ctx, p.TenantID(), allowed, now)
	if e != nil {
		return nil, e
	}
	for _, r := range rows {
		id := uuid.UUID(r.StoreID.Bytes)
		if !slices.Contains(ids, id) {
			continue
		}
		device := uuid.UUID(r.DeviceID.Bytes)
		t := syncTelemetry(r.Telemetry)
		var history *int
		if t != nil && t.History != nil {
			history = &t.History.Percent
		}
		if h, ok := evidence.history[id]; ok && r.DeviceStatus == "active" {
			n := h.Percent
			history = &n
		}
		age := syncAge(now, t, evidence.applied[device])
		out[id] = SyncState(r.DeviceStatus, now, stamp(r.LastHeartbeatAt), interval, age, evidence.inspection[device], history)
	}
	return out, nil
}
