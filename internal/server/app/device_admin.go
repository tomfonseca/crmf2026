package app

import (
	"context"
	"errors"
	"time"

	"github.com/crmf/crmf/internal/server/auth"
	"github.com/crmf/crmf/internal/server/db/control"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var ErrDeviceConflict = errors.New("device state changed")

type StoreDevice struct {
	ID, StoreID uuid.UUID
	Status      string
	Name        *string
	PairedAt    time.Time
	RevokedAt   *time.Time
}
type StoreDevicePage struct {
	Items []StoreDevice
	Next  uuid.UUID
}

// ListDevices deliberately excludes keys, fingerprints, sessions and machine PII.
// Registration status is not evidence of installation/heartbeat/collection.
func (s *StoreCatalog) ListDevices(ctx context.Context, store, after uuid.UUID) (StoreDevicePage, error) {
	if _, err := s.Get(ctx, store); err != nil {
		return StoreDevicePage{}, err
	}
	rows, err := control.New(s.pool).ListHQStoreDevices(ctx, control.ListHQStoreDevicesParams{StoreID: planUUID(store), AfterID: planUUID(after)})
	if err != nil {
		return StoreDevicePage{}, ErrStoreUnavailable
	}
	page := StoreDevicePage{Items: make([]StoreDevice, 0, min(100, len(rows)))}
	for _, r := range rows[:min(100, len(rows))] {
		v := StoreDevice{ID: uuid.UUID(r.ID.Bytes), StoreID: uuid.UUID(r.StoreID.Bytes), Status: r.Status, PairedAt: r.PairedAt.Time}
		if r.Name.Valid {
			v.Name = &r.Name.String
		}
		if r.RevokedAt.Valid {
			v.RevokedAt = &r.RevokedAt.Time
		}
		page.Items = append(page.Items, v)
	}
	if len(rows) > 100 {
		page.Next = page.Items[len(page.Items)-1].ID
	}
	return page, nil
}

// RevokeDevice does not require active billing/store/tenant policy: suspension
// must never prevent security revocation. Locks match pairing/authentication.
func (s *StoreCatalog) RevokeDevice(ctx context.Context, store, device uuid.UUID) error {
	if err := RequirePlatform(ctx, true); err != nil {
		return err
	}
	if store == uuid.Nil || device == uuid.Nil {
		return ErrStoreInvalid
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ErrStoreUnavailable
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := control.New(tx)
	original, err := q.HQStore(ctx, planUUID(store))
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrStoreNotFound
	}
	if err != nil {
		return ErrStoreUnavailable
	}
	if _, err = q.LockDeviceTenant(ctx, original.TenantID); err != nil {
		return ErrStoreUnavailable
	}
	locked, err := q.LockDeviceStore(ctx, planUUID(store))
	if err != nil || locked.TenantID != original.TenantID {
		return ErrStoreUnavailable
	}
	row, err := q.LockHQStoreDevice(ctx, control.LockHQStoreDeviceParams{ID: planUUID(device), StoreID: planUUID(store), TenantID: original.TenantID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrStoreNotFound
	}
	if err != nil {
		return ErrStoreUnavailable
	}
	if row.Status != "active" || row.RevokedAt.Valid {
		return ErrDeviceConflict
	}
	n, err := q.RevokeHQStoreDevice(ctx, control.RevokeHQStoreDeviceParams{ID: planUUID(device), StoreID: planUUID(store), TenantID: original.TenantID})
	if err != nil {
		return ErrStoreUnavailable
	}
	if n != 1 {
		return ErrDeviceConflict
	}
	actor, _ := auth.Principal(ctx)
	if q.DeleteRevokedDeviceChallenges(ctx, planUUID(device)) != nil || q.DeleteRevokedDeviceSessions(ctx, planUUID(device)) != nil || q.AuditHQDeviceRevocation(ctx, control.AuditHQDeviceRevocationParams{ActorUserID: planUUID(actor.UserID()), TenantID: original.TenantID, Target: pgtype.Text{String: device.String(), Valid: true}, StoreID: planUUID(store)}) != nil {
		return ErrStoreUnavailable
	}
	if tx.Commit(ctx) != nil {
		return ErrStoreUnavailable
	}
	return nil
}
