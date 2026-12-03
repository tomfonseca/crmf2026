package tenancy

import (
	"context"
	"github.com/crmf/crmf/internal/rawbatch"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ResolveDeviceIngest is only called with the raw registry's authenticated
// reference. No user context, commercial code, payload filial or global pool can
// select the destination. NULL/legacy enrollments grant no capture authority.
func (m *Manager) ResolveDeviceIngest(ctx context.Context, ref rawbatch.Reference) (*pgxpool.Pool, int32, error) {
	if m == nil {
		return nil, 0, ErrUnavailable
	}
	var filial int32
	e := m.core.QueryRow(ctx, `SELECT e.source_store FROM core.device_enrollments e
 JOIN core.devices d ON d.id=e.id AND d.tenant_id=e.tenant_id AND d.store_id=e.store_id
 JOIN core.stores s ON s.id=e.store_id AND s.tenant_id=e.tenant_id
 WHERE e.id=$1 AND e.tenant_id=$2 AND e.store_id=$3 AND e.status='paired'
 AND e.source_store>0 AND d.status='active' AND d.revoked_at IS NULL AND s.status='active'`, ref.DeviceID, ref.TenantID, ref.StoreID).Scan(&filial)
	if e != nil || filial <= 0 {
		return nil, 0, ErrUnavailable
	}
	pool, e := m.tenantPool(ctx, ref.TenantID)
	return pool, filial, e
}
