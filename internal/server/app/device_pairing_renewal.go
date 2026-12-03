package app

import (
	"context"
	"crypto/sha256"
	"errors"
	"time"

	"github.com/crmf/crmf/internal/server/auth"
	"github.com/crmf/crmf/internal/server/db/control"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Invitation metadata is not a capability. The hash and plaintext never leave
// the issuer transaction except for the once-only plaintext success receipt.
type DevicePairingMetadata struct {
	DeviceID  uuid.UUID `json:"device_id"`
	PairingID uuid.UUID `json:"pairing_id"`
	ExpiresAt time.Time `json:"expires_at"`
}
type DevicePairingRenewalInput struct {
	PreviousPairingID uuid.UUID `json:"previous_pairing_id"`
	StoreVersion      int32     `json:"store_version"`
}

func (s *StoreCatalog) DevicePairing(ctx context.Context, store, device uuid.UUID) (DevicePairingMetadata, error) {
	var result DevicePairingMetadata
	if _, e := s.Get(ctx, store); e != nil {
		return result, e
	}
	if s.enrollments == nil {
		return result, ErrStoreUnavailable
	}
	e := s.pool.QueryRow(ctx, `SELECT e.id,e.pairing_id,c.expires_at FROM core.device_enrollments e JOIN core.pairing_codes c ON c.id=e.pairing_id WHERE e.store_id=$1 AND e.id=$2 AND e.status='pending'`, store, device).Scan(&result.DeviceID, &result.PairingID, &result.ExpiresAt)
	if errors.Is(e, pgx.ErrNoRows) {
		return DevicePairingMetadata{}, ErrStoreNotFound
	}
	if e != nil {
		return DevicePairingMetadata{}, ErrStoreUnavailable
	}
	return result, nil
}

// RenewDevicePairing changes the invitation, NEVER the reserved device/profile
// or a paired key. Locks use the same tenant -> store -> code -> enrollment order
// as deviceauth.Pair. A concurrent redemption wins OR renewal wins, never both.
func (s *StoreCatalog) RenewDevicePairing(ctx context.Context, store, device uuid.UUID, in DevicePairingRenewalInput) (DeviceEnrollmentReceipt, error) {
	var zero DeviceEnrollmentReceipt
	if e := RequirePlatform(ctx, true); e != nil {
		return zero, e
	}
	if store == uuid.Nil || device == uuid.Nil || in.PreviousPairingID == uuid.Nil || in.StoreVersion < 1 {
		return zero, ErrStoreInvalid
	}
	if s.enrollments == nil {
		return zero, ErrStoreUnavailable
	}
	tx, e := s.pool.Begin(ctx)
	if e != nil {
		return zero, ErrStoreUnavailable
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := control.New(tx)
	st, e := q.HQStore(ctx, planUUID(store))
	if errors.Is(e, pgx.ErrNoRows) {
		return zero, ErrStoreNotFound
	}
	if e != nil {
		return zero, ErrStoreUnavailable
	}
	if _, e = lockStorePolicy(ctx, tx, uuid.UUID(st.TenantID.Bytes)); e != nil {
		return zero, e
	}
	locked, e := q.LockDeviceStore(ctx, planUUID(store))
	if e != nil {
		return zero, ErrStoreUnavailable
	}
	if locked.Status != "active" || locked.Version != in.StoreVersion || locked.TenantID != st.TenantID {
		return zero, ErrStoreConflict
	}
	var codeStore uuid.UUID
	var used, revoked *time.Time
	e = tx.QueryRow(ctx, `SELECT store_id,used_at,revoked_at FROM core.pairing_codes WHERE id=$1 AND store_id=$2 FOR UPDATE`, in.PreviousPairingID, store).Scan(&codeStore, &used, &revoked)
	if errors.Is(e, pgx.ErrNoRows) {
		return zero, ErrPairingConflict
	}
	if e != nil {
		return zero, ErrStoreUnavailable
	}
	if codeStore != store || used != nil {
		return zero, ErrPairingConflict
	}
	d := DeviceRegistration{ID: device, StoreID: store}
	var previous, tenant uuid.UUID
	e = tx.QueryRow(ctx, `SELECT name,status,created_at,pairing_id,tenant_id FROM core.device_enrollments WHERE id=$1 AND store_id=$2 FOR UPDATE`, device, store).Scan(&d.Name, &d.Status, &d.CreatedAt, &previous, &tenant)
	if errors.Is(e, pgx.ErrNoRows) {
		return zero, ErrStoreNotFound
	}
	if e != nil {
		return zero, ErrStoreUnavailable
	}
	if d.Status != "pending" || previous != in.PreviousPairingID || tenant != uuid.UUID(st.TenantID.Bytes) {
		return zero, ErrPairingConflict
	}
	var busy bool
	if tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM core.devices WHERE id=$1 OR (store_id=$2 AND status='active'))`, device, store).Scan(&busy) != nil {
		return zero, ErrStoreUnavailable
	}
	if busy {
		return zero, ErrDeviceEnrollmentConflict
	}
	actor, _ := auth.Principal(ctx)
	if _, e = q.ReservePairingIssuer(ctx, planUUID(actor.UserID())); errors.Is(e, pgx.ErrNoRows) {
		return zero, ErrPairingRate
	} else if e != nil {
		return zero, ErrStoreUnavailable
	}
	recent, e := q.RecentStorePairing(ctx, planUUID(store))
	if e != nil {
		return zero, ErrStoreUnavailable
	}
	if recent {
		return zero, ErrPairingRate
	}
	code, e := newPairingCode()
	if e != nil {
		return zero, ErrStoreUnavailable
	}
	digest := sha256.Sum256([]byte(code))
	next, e := uuid.NewV7()
	if e != nil {
		return zero, ErrStoreUnavailable
	}
	if revoked == nil {
		n, err := q.RevokeHQPairing(ctx, control.RevokeHQPairingParams{ID: planUUID(previous), StoreID: planUUID(store)})
		if err != nil {
			return zero, ErrStoreUnavailable
		}
		if n != 1 {
			return zero, ErrPairingConflict
		}
	}
	if q.InsertHQPairing(ctx, control.InsertHQPairingParams{ID: planUUID(next), CodeHash: digest[:], StoreID: planUUID(store), StoreVersion: pgtype.Int4{Int32: in.StoreVersion, Valid: true}}) != nil {
		return zero, ErrStoreUnavailable
	}
	changed, e := tx.Exec(ctx, `UPDATE core.device_enrollments SET pairing_id=$1 WHERE id=$2 AND store_id=$3 AND pairing_id=$4 AND status='pending'`, next, device, store, previous)
	if e != nil {
		return zero, ErrStoreUnavailable
	}
	if changed.RowsAffected() != 1 {
		return zero, ErrPairingConflict
	}
	var expires time.Time
	if tx.QueryRow(ctx, `SELECT expires_at FROM core.pairing_codes WHERE id=$1`, next).Scan(&expires) != nil {
		return zero, ErrStoreUnavailable
	}
	if _, e = tx.Exec(ctx, `INSERT INTO core.audit_log(actor_user_id,tenant_id,action,target,detail) VALUES($1,$2,'hq.device_pairing_renewed',$3,jsonb_build_object('store_id',$4::uuid,'previous_pairing_id',$5::uuid,'pairing_id',$6::uuid))`, actor.UserID(), tenant, device.String(), store, previous, next); e != nil {
		return zero, ErrStoreUnavailable
	}
	if tx.Commit(ctx) != nil {
		return zero, ErrStoreUnavailable
	}
	d.PairingExpiresAt = &expires
	return DeviceEnrollmentReceipt{Device: d, Code: code, Delivery: "not_requested"}, nil
}
