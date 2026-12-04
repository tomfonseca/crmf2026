package app

import (
	"context"
	"errors"

	"github.com/crmf/crmf/internal/server/auth"
	"github.com/crmf/crmf/internal/server/db/control"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// SourceStoreTakenError is resolved only from the permanent registry in the
// requested store's tenant. HTTP may disclose it only to a platform session.
type SourceStoreTakenError struct {
	StoreID              uuid.UUID
	StoreCode, StoreName string
}

func (e *SourceStoreTakenError) Error() string { return "ERP branch belongs to another store" }
func (e *SourceStoreTakenError) Unwrap() error { return ErrDeviceEnrollmentConflict }

func sourceStoreConflict(ctx context.Context, db control.DBTX, tenant, store uuid.UUID, source *int32) error {
	if source == nil {
		return nil
	}
	row, e := control.New(db).HQSourceStoreConflict(ctx, control.HQSourceStoreConflictParams{TenantID: planUUID(tenant), SourceStore: *source, RequestedStore: planUUID(store)})
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return ErrStoreUnavailable
	}
	return &SourceStoreTakenError{StoreID: uuid.UUID(row.ID.Bytes), StoreCode: row.Code, StoreName: row.Name}
}

// CancelDeviceEnrollment uses tenant -> store -> code -> enrollment locks, like
// Pair/Renew. It works even for a suspended network/inactive store. No source
// binding, enrollment identity, paired device or history is ever erased.
func (s *StoreCatalog) CancelDeviceEnrollment(ctx context.Context, store, device uuid.UUID) error {
	if e := RequirePlatform(ctx, true); e != nil {
		return e
	}
	if store == uuid.Nil || device == uuid.Nil {
		return ErrStoreInvalid
	}
	tx, e := s.pool.Begin(ctx)
	if e != nil {
		return ErrStoreUnavailable
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := control.New(tx)
	st, e := q.HQStore(ctx, planUUID(store))
	if errors.Is(e, pgx.ErrNoRows) {
		return ErrStoreNotFound
	}
	if e != nil {
		return ErrStoreUnavailable
	}
	if _, e = q.LockDeviceTenant(ctx, st.TenantID); e != nil {
		return ErrStoreUnavailable
	}
	locked, e := q.LockDeviceStore(ctx, planUUID(store))
	if e != nil || locked.TenantID != st.TenantID {
		return ErrStoreUnavailable
	}
	pairing, e := q.HQEnrollmentBinding(ctx, control.HQEnrollmentBindingParams{ID: planUUID(device), StoreID: planUUID(store), TenantID: st.TenantID})
	if errors.Is(e, pgx.ErrNoRows) {
		return ErrStoreNotFound
	}
	if e != nil {
		return ErrStoreUnavailable
	}
	used, e := q.LockHQEnrollmentCode(ctx, control.LockHQEnrollmentCodeParams{ID: pairing, StoreID: planUUID(store)})
	if e != nil {
		return ErrStoreUnavailable
	}
	status, e := q.LockHQEnrollment(ctx, control.LockHQEnrollmentParams{ID: planUUID(device), StoreID: planUUID(store), TenantID: st.TenantID})
	if e != nil {
		return ErrStoreUnavailable
	}
	if status == "cancelled" {
		return nil
	}
	if status != "pending" || used.Valid {
		return ErrDeviceEnrollmentConflict
	}
	if _, e = q.RevokeHQPairing(ctx, control.RevokeHQPairingParams{ID: pairing, StoreID: planUUID(store)}); e != nil {
		return ErrStoreUnavailable
	}
	n, e := q.CancelHQEnrollment(ctx, control.CancelHQEnrollmentParams{ID: planUUID(device), StoreID: planUUID(store), TenantID: st.TenantID})
	if e != nil {
		return ErrStoreUnavailable
	}
	if n != 1 {
		return ErrDeviceEnrollmentConflict
	}
	actor, _ := auth.Principal(ctx)
	if e = q.AuditHQEnrollmentCancellation(ctx, control.AuditHQEnrollmentCancellationParams{ActorUserID: planUUID(actor.UserID()), TenantID: st.TenantID, Target: pgtype.Text{String: device.String(), Valid: true}, StoreID: planUUID(store), PairingID: pairing}); e != nil {
		return ErrStoreUnavailable
	}
	if tx.Commit(ctx) != nil {
		return ErrStoreUnavailable
	}
	return nil
}
