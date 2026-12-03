package tenancy

import (
	"context"
	"github.com/crmf/crmf/internal/server/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ReadStore resolves the tenant from the registered store, never a caller's
// tenant/schema selector. Even platform support receives a read-only transaction.
func (m *Manager) ReadStore(ctx context.Context, store uuid.UUID, read func(pgx.Tx) error) error {
	scope, ok := auth.Principal(ctx)
	if !ok || store == uuid.Nil {
		return auth.ErrForbidden
	}
	switch scope.Realm() {
	case auth.Tenant:
		if scope.RequireStore(store) != nil {
			return auth.ErrStoreNotFound
		}
	case auth.Platform:
		allowed := false
		for _, grant := range scope.Grants() {
			if grant.Role == "platform_admin" || grant.Role == "platform_support" {
				allowed = true
			}
		}
		if !allowed {
			return auth.ErrForbidden
		}
	default:
		return auth.ErrForbidden
	}
	if m == nil || read == nil {
		return ErrUnavailable
	}
	var tenant uuid.UUID
	if err := m.core.QueryRow(ctx, "SELECT tenant_id FROM core.stores WHERE id=$1", store).Scan(&tenant); err != nil {
		return ErrUnavailable
	}
	if scope.Realm() == auth.Tenant && tenant != scope.TenantID() {
		return auth.ErrStoreNotFound
	}
	pool, err := m.tenantPool(ctx, tenant)
	if err != nil {
		return err
	}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return ErrUnavailable
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if err = read(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
