package deviceauth

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/netip"
	"time"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/crmf/crmf/internal/server/db/control"
	"github.com/crmf/crmf/internal/shared/installprotocol"
	"github.com/crmf/crmf/internal/shared/paircode"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var (
	ErrInstallStoreUnavailable = errors.New("installation store unavailable")
	ErrInstallPlanUnavailable  = errors.New("installation plan unavailable")
)

// PrevalidateInstallation never consumes a code or creates/replaces a device.
// Only bounded attempt counters commit. A caller cannot use this observation as
// authority to bypass Pair's independent, transactional revalidation.
func (s *Service) PrevalidateInstallation(ctx context.Context, ip netip.Addr, code string) (installprotocol.Destination, error) {
	var zero installprotocol.Destination
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	// Validation and actual pairing share the existing proof budget. This adds
	// neither an unlimited code oracle nor a new unaudited counter namespace.
	if e := s.gate(ctx, "pair", ip, code); e != nil {
		return zero, e
	}
	if !paircode.Valid(code) {
		return zero, ErrDenied
	}
	hash := sha256.Sum256([]byte(code))
	tx, e := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if e != nil {
		return zero, ErrUnavailable
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := control.New(tx)
	owner, e := q.DevicePairingOwner(ctx, hash[:])
	if e != nil {
		return zero, storage(e)
	}
	_, policyErr := app.LockDevicePairingPolicy(ctx, tx, uuid.UUID(owner.TenantID.Bytes))
	if errors.Is(policyErr, app.ErrStoreUnavailable) && !errors.Is(policyErr, app.ErrPlanUnavailable) {
		return zero, ErrUnavailable
	}
	store, e := q.LockDeviceStore(ctx, owner.StoreID)
	if e != nil {
		return zero, storage(e)
	}
	proof, e := q.LockDevicePairing(ctx, hash[:])
	if e != nil {
		return zero, storage(e)
	}
	if store.TenantID != owner.TenantID || proof.StoreID != owner.StoreID || !proof.StoreVersion.Valid || proof.StoreVersion.Int32 != store.Version || proof.UsedAt.Valid || proof.RevokedAt.Valid || !proof.ExpiresAt.Valid {
		return zero, ErrDenied
	}
	d := installprotocol.Destination{Protocol: installprotocol.PreflightProtocol, Identity: rawprotocol.Identity{TenantID: uuid.UUID(owner.TenantID.Bytes), StoreID: uuid.UUID(owner.StoreID.Bytes)}, ExpiresAt: proof.ExpiresAt.Time.UTC()}
	// Preserve the lock order of enrollment/renewal/pair: policy, store, proof,
	// reservation. A pending reservation with an immutable ERP binding is required.
	e = tx.QueryRow(ctx, `SELECT e.id,e.name,e.source_store,clock_timestamp()
 FROM core.device_enrollments e JOIN core.pairing_codes c ON c.id=e.pairing_id
 WHERE c.code_hash=$1 AND e.store_id=$2 AND e.tenant_id=$3 AND e.status='pending'
 AND e.source_store IS NOT NULL AND e.source_store>0 AND c.expires_at>clock_timestamp()
 AND NOT EXISTS(SELECT 1 FROM core.devices WHERE store_id=e.store_id AND status='active')
 FOR UPDATE OF e`, hash[:], owner.StoreID, owner.TenantID).Scan(&d.DeviceID, &d.DeviceName, &d.SourceStore, &d.ServerTime)
	if e != nil {
		return zero, storage(e)
	}
	// Report eligibility only after a live pending proof has been validated.
	// Unknown, expired, used and revoked codes all remain indistinguishable.
	if store.Status != "active" || errors.Is(policyErr, app.ErrStoreNetworkUnavailable) {
		return zero, ErrInstallStoreUnavailable
	}
	if errors.Is(policyErr, app.ErrPlanUnavailable) {
		return zero, ErrInstallPlanUnavailable
	}
	if policyErr != nil {
		return zero, ErrUnavailable
	}
	st, e := q.HQStore(ctx, owner.StoreID)
	if e != nil {
		return zero, storage(e)
	}
	d.NetworkName = st.NetworkName
	d.StoreName = st.Name
	d.ERP = st.Erp
	d.Timezone = st.Timezone
	d.ServerTime = d.ServerTime.UTC()
	interval, e := app.DeviceConfiguredInterval(ctx, tx, d.TenantID)
	if e != nil || interval == nil || *interval < 10 || *interval > 86400 {
		return zero, ErrInstallPlanUnavailable
	}
	d.HotInterval = int32(*interval)
	if !d.Valid() {
		return zero, ErrDenied
	}
	// Rollback releases locks; no "checked" flag, reservation mutation, identity,
	// audit containing proof/name, or expiration extension is written here.
	return d, nil
}
