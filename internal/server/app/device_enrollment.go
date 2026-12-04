package app

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/crmf/crmf/internal/server/auth"
	"github.com/crmf/crmf/internal/server/db/control"
	"github.com/crmf/crmf/internal/shared/machineinfo"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

var ErrDeviceEnrollmentConflict = errors.New("store already has an active or pending extractor; preserve original device")
var ErrDeviceDeliveryUnavailable = errors.New("device instruction delivery unavailable")

// Only the permanent source-to-store guard denotes a business conflict.
// Other constraints, permissions and connectivity failures stay unavailable.
func deviceEnrollmentInsertError(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23514" && pg.ConstraintName == "device_source_binding_store_match" {
		return ErrDeviceEnrollmentConflict
	}
	return ErrStoreUnavailable
}

type DeviceRegistration struct {
	ID               uuid.UUID           `json:"id"`
	StoreID          uuid.UUID           `json:"store_id"`
	Name             string              `json:"name"`
	SourceStore      *int32              `json:"source_store,omitempty"`
	Status           string              `json:"status"`
	CreatedAt        time.Time           `json:"created_at"`
	PairedAt         *time.Time          `json:"paired_at,omitempty"`
	PairingExpiresAt *time.Time          `json:"pairing_expires_at,omitempty"`
	AgentVersion     *string             `json:"agent_version,omitempty"`
	LastContact      *time.Time          `json:"last_contact_at,omitempty"`
	Inventory        *machineinfo.Report `json:"inventory,omitempty"`
}
type DeviceRegistrationPage struct {
	Items          []DeviceRegistration `json:"items"`
	Next           *uuid.UUID           `json:"next_cursor,omitempty"`
	EmailAvailable bool                 `json:"email_available"`
}
type DeviceEnrollmentInput struct {
	Name         string `json:"name"`
	SourceStore  *int32 `json:"source_store,omitempty"`
	StoreVersion int32  `json:"store_version"`
	SendEmail    bool   `json:"send_email"`
	CopyNetwork  bool   `json:"copy_network"`
}
type DeviceEnrollmentReceipt struct {
	Device   DeviceRegistration `json:"device"`
	Code     string             `json:"code"`
	Delivery string             `json:"delivery_status"`
}

func (DeviceEnrollmentReceipt) String() string   { return "[redacted device enrollment]" }
func (DeviceEnrollmentReceipt) GoString() string { return "[redacted device enrollment]" }

type DeviceSetupProfile struct {
	Schema      int       `json:"schema_version"`
	SourceStore *int32    `json:"source_store,omitempty"`
	DeviceID    uuid.UUID `json:"expected_device_id"`
	TenantID    uuid.UUID `json:"expected_tenant_id"`
	StoreID     uuid.UUID `json:"expected_store_id"`
	DeviceName  string    `json:"device_name"`
	StoreName   string    `json:"store_name"`
	NetworkName string    `json:"network_name"`
	Origin      string    `json:"origin"`
	DownloadURL string    `json:"download_url,omitempty"`
	Timezone    string    `json:"timezone"`
	ERP         string    `json:"erp"`
	Interval    int       `json:"interval_seconds"`
}
type DeviceInstructions struct {
	Profile     DeviceSetupProfile
	Code        string
	ExpiresAt   time.Time
	CopyNetwork bool
}

func (DeviceInstructions) String() string   { return "[redacted device instructions]" }
func (DeviceInstructions) GoString() string { return "[redacted device instructions]" }

// Delivery resolves recipients from server-owned memberships. No email address
// or arbitrary destination supplied by HTTP is accepted by this capability.
type DeviceInstructionDelivery interface {
	SendDeviceInstructions(context.Context, DeviceInstructions) error
}
type DeviceEnrollmentOptions struct {
	Origin      string
	DownloadURL string
	Delivery    DeviceInstructionDelivery
}

func (s *StoreCatalog) WithDeviceEnrollments(o DeviceEnrollmentOptions) (*StoreCatalog, error) {
	for index, raw := range []string{o.Origin, o.DownloadURL} {
		// Enrollment/pairing may be operated manually without a distributable installer.
		if index == 1 && raw == "" {
			continue
		}
		u, e := url.Parse(raw)
		if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(raw, "\\\r\n") {
			return nil, ErrStoreInvalid
		}
	}
	u, _ := url.Parse(o.Origin)
	if u.Path != "" || u.Opaque != "" {
		return nil, ErrStoreInvalid
	}
	copy := *s
	copy.enrollments = &o
	return &copy, nil
}

// Legacy issuance must not invalidate a pending device-bound invitation, even
// if its UI capability is disabled. Schema-24 installations remain read-compatible.
func reservedDeviceStore(ctx context.Context, tx pgx.Tx, store uuid.UUID) (bool, error) {
	var available bool
	if e := tx.QueryRow(ctx, `SELECT to_regclass('core.device_enrollments') IS NOT NULL`).Scan(&available); e != nil || !available {
		return false, e
	}
	var bound bool
	e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM core.device_enrollments WHERE store_id=$1 AND status IN ('pending','paired'))`, store).Scan(&bound)
	return bound, e
}
func validDeviceEnrollment(in DeviceEnrollmentInput) bool {
	return (in.SourceStore == nil || *in.SourceStore > 0) && in.StoreVersion > 0 && in.Name != "" && strings.TrimSpace(in.Name) == in.Name && utf8.ValidString(in.Name) && utf8.RuneCountInString(in.Name) <= 100 && !strings.ContainsFunc(in.Name, unicode.IsControl) && (!in.CopyNetwork || in.SendEmail)
}
func (s *StoreCatalog) DeviceRegistrations(ctx context.Context, store, after uuid.UUID) (DeviceRegistrationPage, error) {
	zero := DeviceRegistrationPage{}
	if _, e := s.Get(ctx, store); e != nil {
		return zero, e
	}
	if s.enrollments == nil {
		return zero, ErrStoreUnavailable
	}
	rows, e := s.pool.Query(ctx, `SELECT devices.id,devices.store_id,devices.name,devices.source_store,devices.status,devices.created_at,devices.paired_at,devices.expires_at,d.agent_version,d.last_heartbeat_at,o.telemetry->'inventory' FROM (
 SELECT e.id,e.store_id,e.name,e.source_store,CASE WHEN d.status='revoked' THEN 'revoked' WHEN d.id IS NOT NULL THEN 'active' ELSE e.status END status,e.created_at,d.paired_at,c.expires_at
 FROM core.device_enrollments e JOIN core.pairing_codes c ON c.id=e.pairing_id LEFT JOIN core.devices d ON d.id=e.id AND d.store_id=e.store_id WHERE e.store_id=$1
 UNION ALL SELECT d.id,d.store_id,'Dispositivo existente',NULL::integer,d.status,d.created_at,d.paired_at,NULL::timestamptz FROM core.devices d WHERE d.store_id=$1 AND NOT EXISTS(SELECT 1 FROM core.device_enrollments e WHERE e.id=d.id)
 ) devices LEFT JOIN core.devices d ON d.id=devices.id AND d.store_id=devices.store_id LEFT JOIN core.device_observations o ON o.device_id=d.id WHERE devices.id>$2 ORDER BY devices.id LIMIT 101`, store, after)
	if e != nil {
		return zero, ErrStoreUnavailable
	}
	defer rows.Close()
	page := DeviceRegistrationPage{Items: make([]DeviceRegistration, 0), EmailAvailable: s.enrollments.Delivery != nil}
	for rows.Next() {
		var d DeviceRegistration
		var rawInventory []byte
		if rows.Scan(&d.ID, &d.StoreID, &d.Name, &d.SourceStore, &d.Status, &d.CreatedAt, &d.PairedAt, &d.PairingExpiresAt, &d.AgentVersion, &d.LastContact, &rawInventory) != nil {
			return zero, ErrStoreUnavailable
		}
		if report, e := machineinfo.Decode(rawInventory); e == nil {
			d.Inventory = &report
		}
		page.Items = append(page.Items, d)
	}
	if rows.Err() != nil {
		return zero, ErrStoreUnavailable
	}
	if len(page.Items) > 100 {
		id := page.Items[99].ID
		page.Next = &id
		page.Items = page.Items[:100]
	}
	return page, nil
}
func (s *StoreCatalog) DeviceSetupProfile(ctx context.Context, store, device uuid.UUID) (DeviceSetupProfile, error) {
	var p DeviceSetupProfile
	st, e := s.Get(ctx, store)
	if e != nil {
		return p, e
	}
	if s.enrollments == nil {
		return p, ErrStoreUnavailable
	}
	e = s.pool.QueryRow(ctx, `SELECT id,name,source_store FROM core.device_enrollments WHERE store_id=$1 AND id=$2 AND status='pending'`, store, device).Scan(&p.DeviceID, &p.DeviceName, &p.SourceStore)
	if errors.Is(e, pgx.ErrNoRows) {
		return DeviceSetupProfile{}, ErrStoreNotFound
	}
	if e != nil {
		return DeviceSetupProfile{}, ErrStoreUnavailable
	}
	tx, e := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if e != nil {
		return DeviceSetupProfile{}, ErrStoreUnavailable
	}
	defer func() { _ = tx.Rollback(ctx) }()
	interval, e := DeviceConfiguredInterval(ctx, tx, st.TenantID)
	if e != nil || interval == nil || *interval < 60 || *interval > 86400 {
		return DeviceSetupProfile{}, ErrStoreUnavailable
	}
	p.Schema = 1
	if p.SourceStore != nil {
		p.Schema = 2
	}
	p.StoreID = st.ID
	p.TenantID = st.TenantID
	p.StoreName = st.Fields.Name
	p.NetworkName = st.NetworkName
	p.Origin = s.enrollments.Origin
	p.DownloadURL = s.enrollments.DownloadURL
	p.Timezone = st.Fields.Timezone
	p.ERP = st.Fields.ERP
	p.Interval = *interval
	return p, nil
}
func (s *StoreCatalog) CreateDeviceEnrollment(ctx context.Context, store uuid.UUID, in DeviceEnrollmentInput) (DeviceEnrollmentReceipt, error) {
	var zero DeviceEnrollmentReceipt
	if e := RequirePlatform(ctx, true); e != nil {
		return zero, e
	}
	if store == uuid.Nil || !validDeviceEnrollment(in) {
		return zero, ErrStoreInvalid
	}
	if s.enrollments == nil {
		return zero, ErrStoreUnavailable
	}
	if in.SendEmail && s.enrollments.Delivery == nil {
		return zero, ErrDeviceDeliveryUnavailable
	}
	tx, e := s.pool.Begin(ctx)
	if e != nil {
		return zero, ErrStoreUnavailable
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := control.New(tx)
	actor, _ := auth.Principal(ctx)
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
	if locked.Status != "active" || locked.Version != in.StoreVersion {
		return zero, ErrStoreConflict
	}
	var busy bool
	if tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM core.devices WHERE store_id=$1 AND status='active') OR EXISTS(SELECT 1 FROM core.device_enrollments WHERE store_id=$1 AND status='pending')`, store).Scan(&busy) != nil {
		return zero, ErrStoreUnavailable
	}
	if busy {
		return zero, ErrDeviceEnrollmentConflict
	}
	if e = sourceStoreConflict(ctx, tx, uuid.UUID(st.TenantID.Bytes), store, in.SourceStore); e != nil {
		return zero, e
	}
	if _, e = q.ReservePairingIssuer(ctx, planUUID(actor.UserID())); errors.Is(e, pgx.ErrNoRows) {
		return zero, ErrPairingRate
	} else if e != nil {
		return zero, ErrStoreUnavailable
	}
	code, e := newPairingCode()
	if e != nil {
		return zero, ErrStoreUnavailable
	}
	digest := sha256.Sum256([]byte(code))
	device, e := uuid.NewV7()
	if e != nil {
		return zero, ErrStoreUnavailable
	}
	pair, e := uuid.NewV7()
	if e != nil {
		return zero, ErrStoreUnavailable
	}
	if q.RevokeStorePairings(ctx, planUUID(store)) != nil {
		return zero, ErrStoreUnavailable
	}
	if q.InsertHQPairing(ctx, control.InsertHQPairingParams{ID: planUUID(pair), CodeHash: digest[:], StoreID: planUUID(store), StoreVersion: pgtype.Int4{Int32: in.StoreVersion, Valid: true}}) != nil {
		return zero, ErrStoreUnavailable
	}
	d := DeviceRegistration{ID: device, StoreID: store, Name: in.Name, Status: "pending"}
	e = tx.QueryRow(ctx, `INSERT INTO core.device_enrollments(id,store_id,tenant_id,name,pairing_id,created_by,source_store) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING created_at`, device, store, uuid.UUID(st.TenantID.Bytes), in.Name, pair, actor.UserID(), in.SourceStore).Scan(&d.CreatedAt)
	if e != nil {
		mapped := deviceEnrollmentInsertError(e)
		if errors.Is(mapped, ErrDeviceEnrollmentConflict) {
			// A trigger can detect a concurrent direct registry insert. PostgreSQL has
			// aborted this transaction; resolve metadata only AFTER its rollback.
			if tx.Rollback(ctx) != nil {
				return zero, ErrStoreUnavailable
			}
			if conflict := sourceStoreConflict(ctx, s.pool, uuid.UUID(st.TenantID.Bytes), store, in.SourceStore); conflict != nil {
				return zero, conflict
			}
			return zero, ErrStoreUnavailable
		}
		return zero, mapped
	}
	var expires time.Time
	if tx.QueryRow(ctx, `SELECT expires_at FROM core.pairing_codes WHERE id=$1`, pair).Scan(&expires) != nil {
		return zero, ErrStoreUnavailable
	}
	d.PairingExpiresAt = &expires
	if e = auditPairing(ctx, q, uuid.UUID(st.TenantID.Bytes), store, pair, "hq.device_enrollment_created"); e != nil {
		return zero, e
	}
	if tx.Commit(ctx) != nil {
		return zero, ErrStoreUnavailable
	}
	receipt := DeviceEnrollmentReceipt{Device: d, Code: code, Delivery: "not_requested"}
	if in.SendEmail {
		// The reservation is committed. A delivery failure NEVER rolls it back or
		// authorizes repeating creation / issuing a different identity or code.
		receipt.Delivery = "unconfirmed"
		p, pe := s.DeviceSetupProfile(ctx, store, device)
		if pe == nil && s.enrollments.Delivery.SendDeviceInstructions(ctx, DeviceInstructions{Profile: p, Code: code, ExpiresAt: expires, CopyNetwork: in.CopyNetwork}) == nil {
			receipt.Delivery = "accepted"
		}
	}
	return receipt, nil
}
