package deviceauth

import (
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"net/netip"
	"time"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/crmf/crmf/internal/server/db/control"
	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/crmf/crmf/internal/shared/paircode"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	pool        *pgxpool.Pool
	signer      *Signer
	historyCold bool
}

// Enabled only after the private pipeline and durable cold queue are ready.
func (s *Service) EnableHistoryCold() { s.historyCold = true }
func (s *Service) HistoryColdEnabled(ctx context.Context, tenant uuid.UUID) bool {
	if !s.historyCold {
		return false
	}
	var ready bool
	return s.pool.QueryRow(ctx, `SELECT schema_version>=5 FROM core.tenants WHERE id=$1`, tenant).Scan(&ready) == nil && ready
}

func New(pool *pgxpool.Pool, signer *Signer) (*Service, error) {
	if pool == nil || signer == nil || len(signer.key) != 64 || signer.kid == uuid.Nil {
		return nil, ErrUnavailable
	}
	return &Service{pool: pool, signer: signer}, nil
}
func id(u uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: u, Valid: true} }
func storage(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrDenied
	}
	return ErrUnavailable
}
func (s *Service) slot(kind, raw string) int32 {
	m := hmac.New(sha256.New, s.signer.rateKey[:])
	_, _ = m.Write([]byte(kind + "\x00" + raw))
	b := m.Sum(nil)
	return int32(binary.BigEndian.Uint16(b[:2]) & 4095)
}

// Counters commit BEFORE lookup/cryptography, including failed attempts. Fixed
// secret-assigned slots cap table growth; collisions conservatively share limits.
func (s *Service) gate(ctx context.Context, purpose string, ip netip.Addr, proof string) error {
	if !ip.IsValid() || ip.IsUnspecified() || ip.IsMulticast() {
		return ErrDenied
	}
	if len(proof) > 64 {
		proof = "invalid"
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ErrUnavailable
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := control.New(tx)
	for _, a := range []control.ReserveDeviceAttemptParams{
		{Purpose: purpose, Kind: "global", Slot: 0, Maximum: 1000},
		{Purpose: purpose, Kind: "ip", Slot: s.slot(purpose+"/ip", ip.Unmap().WithZone("").String()), Maximum: 20},
		{Purpose: purpose, Kind: "proof", Slot: s.slot(purpose+"/proof", proof), Maximum: 5},
	} {
		if _, err = q.ReserveDeviceAttempt(ctx, a); errors.Is(err, pgx.ErrNoRows) {
			if tx.Commit(ctx) != nil {
				return ErrUnavailable
			}
			return ErrRate
		} else if err != nil {
			return ErrUnavailable
		}
	}
	if tx.Commit(ctx) != nil {
		return ErrUnavailable
	}
	return nil
}
func audit(ctx context.Context, q *control.Queries, p Principal, action string) error {
	if q.AuditDeviceAuthentication(ctx, control.AuditDeviceAuthenticationParams{ActorDeviceID: id(p.device), TenantID: id(p.tenant), Action: action, Target: pgtype.Text{String: p.device.String(), Valid: true}}) != nil {
		return ErrUnavailable
	}
	return nil
}

// Pair consumes an existing QG-issued code, never issuing a human session. Proof
// of possession prevents burning a valid code into an unusable/unowned public key.
func (s *Service) Pair(ctx context.Context, ip netip.Addr, code string, public ed25519.PublicKey, signature []byte) (Principal, error) {
	zero := Principal{}
	if err := s.gate(ctx, "pair", ip, code); err != nil {
		return zero, err
	}
	if !paircode.Valid(code) || len(public) != 32 || len(signature) != 64 || !ed25519.Verify(public, deviceproof.PairMessage(code, public), signature) {
		return zero, ErrDenied
	}
	hash := sha256.Sum256([]byte(code))
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return zero, ErrUnavailable
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := control.New(tx)
	owner, err := q.DevicePairingOwner(ctx, hash[:])
	if err != nil {
		return zero, storage(err)
	}
	if _, err = app.LockDevicePairingPolicy(ctx, tx, uuid.UUID(owner.TenantID.Bytes)); err != nil {
		if errors.Is(err, app.ErrStoreUnavailable) {
			return zero, ErrUnavailable
		}
		return zero, ErrDenied
	}
	store, err := q.LockDeviceStore(ctx, owner.StoreID)
	if err != nil {
		return zero, storage(err)
	}
	codeRow, err := q.LockDevicePairing(ctx, hash[:])
	if err != nil {
		return zero, storage(err)
	}
	if store.TenantID != owner.TenantID || codeRow.StoreID != store.ID || store.Status != "active" || !codeRow.StoreVersion.Valid || codeRow.StoreVersion.Int32 != store.Version || codeRow.UsedAt.Valid || codeRow.RevokedAt.Valid {
		return zero, ErrDenied
	}
	if q.LockDevicePublicKey(ctx, public) != nil {
		return zero, ErrUnavailable
	}
	used, err := q.DevicePublicKeyUsed(ctx, public)
	if err != nil {
		return zero, ErrUnavailable
	}
	if used {
		return zero, ErrDenied
	}
	n, err := q.ConsumeDevicePairing(ctx, hash[:])
	if err != nil {
		return zero, ErrUnavailable
	}
	if n != 1 {
		return zero, ErrDenied
	}
	device, err := uuid.NewV7()
	if err != nil {
		return zero, ErrUnavailable
	}
	// A QG reservation fixes identity before enrollment; it cannot silently
	// replace an existing extractor. Legacy codes keep their original protocol.
	var reserved uuid.UUID
	var enrollmentState string
	err = tx.QueryRow(ctx, `SELECT e.id,e.status FROM core.device_enrollments e JOIN core.pairing_codes c ON c.id=e.pairing_id WHERE c.code_hash=$1 AND e.store_id=$2 AND e.tenant_id=$3 FOR UPDATE OF e`, hash[:], owner.StoreID, owner.TenantID).Scan(&reserved, &enrollmentState)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return zero, ErrUnavailable
	}
	if reserved == uuid.Nil {
		var bound bool
		if tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM core.device_enrollments WHERE store_id=$1 AND status IN ('pending','paired'))`, owner.StoreID).Scan(&bound) != nil {
			return zero, ErrUnavailable
		}
		if bound {
			return zero, ErrDenied
		}
	}
	if reserved != uuid.Nil {
		if enrollmentState != "pending" {
			return zero, ErrDenied
		}
		var active bool
		if tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM core.devices WHERE store_id=$1 AND status='active')`, owner.StoreID).Scan(&active) != nil {
			return zero, ErrUnavailable
		}
		if active {
			return zero, ErrDenied
		}
		device = reserved
		if _, err = tx.Exec(ctx, `UPDATE core.device_enrollments SET status='paired' WHERE id=$1 AND status='pending'`, reserved); err != nil {
			return zero, ErrUnavailable
		}
	}
	p := Principal{device, uuid.UUID(owner.TenantID.Bytes), uuid.UUID(owner.StoreID.Bytes)}
	if q.RevokeReplacedDevices(ctx, owner.StoreID) != nil || q.InsertPairedDevice(ctx, control.InsertPairedDeviceParams{ID: id(device), TenantID: owner.TenantID, StoreID: owner.StoreID, PublicKey: public}) != nil {
		return zero, ErrUnavailable
	}
	if audit(ctx, q, p, "device.paired") != nil || tx.Commit(ctx) != nil {
		return zero, ErrUnavailable
	}
	return p, nil
}
func (s *Service) lock(ctx context.Context, tx pgx.Tx, device uuid.UUID) (Principal, ed25519.PublicKey, error) {
	zero := Principal{}
	q := control.New(tx)
	owner, err := q.DeviceOwner(ctx, id(device))
	if err != nil {
		return zero, nil, storage(err)
	}
	if _, err = q.LockDeviceTenant(ctx, owner.TenantID); err != nil {
		return zero, nil, storage(err)
	}
	store, err := q.LockDeviceStore(ctx, owner.StoreID)
	if err != nil {
		return zero, nil, storage(err)
	}
	row, err := q.LockAuthenticationDevice(ctx, id(device))
	if err != nil {
		return zero, nil, storage(err)
	}
	if row.Status != "active" || row.RevokedAt.Valid || row.TenantID != owner.TenantID || row.StoreID != store.ID || store.TenantID != row.TenantID || len(row.PublicKey) != 32 {
		return zero, nil, ErrDenied
	}
	return Principal{device, uuid.UUID(row.TenantID.Bytes), uuid.UUID(row.StoreID.Bytes)}, row.PublicKey, nil
}

type Challenge struct {
	ID        uuid.UUID
	Nonce     string
	ExpiresAt time.Time
}

func (s *Service) Challenge(ctx context.Context, ip netip.Addr, device uuid.UUID) (Challenge, error) {
	zero := Challenge{}
	if err := s.gate(ctx, "challenge", ip, device.String()); err != nil {
		return zero, err
	}
	if device == uuid.Nil {
		return zero, ErrDenied
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return zero, ErrUnavailable
	}
	defer func() { _ = tx.Rollback(ctx) }()
	p, _, err := s.lock(ctx, tx, device)
	if err != nil {
		return zero, err
	}
	q := control.New(tx)
	if q.PruneDeviceChallenges(ctx, id(device)) != nil {
		return zero, ErrUnavailable
	}
	count, err := q.CountDeviceChallenges(ctx, id(device))
	if err != nil {
		return zero, ErrUnavailable
	}
	if count >= 5 {
		return zero, ErrRate
	}
	var nonce [32]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		return zero, ErrUnavailable
	}
	hash := sha256.Sum256(nonce[:])
	key, err := uuid.NewV7()
	if err != nil {
		return zero, ErrUnavailable
	}
	expiry, err := q.InsertDeviceChallenge(ctx, control.InsertDeviceChallengeParams{ID: id(key), DeviceID: id(device), NonceHash: hash[:]})
	if err != nil {
		return zero, ErrUnavailable
	}
	if audit(ctx, q, p, "device.challenge_issued") != nil || tx.Commit(ctx) != nil {
		return zero, ErrUnavailable
	}
	return Challenge{key, base64.RawURLEncoding.EncodeToString(nonce[:]), expiry.Time}, nil
}

type Access struct {
	Token     string
	ExpiresAt time.Time
}

func (s *Service) Exchange(ctx context.Context, ip netip.Addr, device, challenge uuid.UUID, rawNonce string, signature []byte) (Access, error) {
	zero := Access{}
	if err := s.gate(ctx, "token", ip, device.String()); err != nil {
		return zero, err
	}
	if len(rawNonce) != 43 {
		return zero, ErrDenied
	}
	nonce, err := base64.RawURLEncoding.Strict().DecodeString(rawNonce)
	if err != nil || len(nonce) != 32 || base64.RawURLEncoding.EncodeToString(nonce) != rawNonce || len(signature) != 64 || device == uuid.Nil || challenge == uuid.Nil {
		return zero, ErrDenied
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return zero, ErrUnavailable
	}
	defer func() { _ = tx.Rollback(ctx) }()
	p, public, err := s.lock(ctx, tx, device)
	if err != nil {
		return zero, err
	}
	q := control.New(tx)
	c, err := q.LockDeviceChallenge(ctx, control.LockDeviceChallengeParams{ID: id(challenge), DeviceID: id(device)})
	if err != nil {
		return zero, storage(err)
	}
	hash := sha256.Sum256(nonce)
	if c.Purpose != "session" || c.ConsumedAt.Valid || !hmac.Equal(c.NonceHash, hash[:]) {
		return zero, ErrDenied
	}
	valid := ed25519.Verify(public, deviceproof.ChallengeMessage(device, challenge, nonce), signature)
	n, err := q.ConsumeDeviceChallenge(ctx, control.ConsumeDeviceChallengeParams{ID: id(challenge), DeviceID: id(device)})
	if err != nil {
		return zero, ErrUnavailable
	}
	if n != 1 {
		return zero, ErrDenied
	}
	if !valid {
		if audit(ctx, q, p, "device.proof_rejected") != nil || tx.Commit(ctx) != nil {
			return zero, ErrUnavailable
		}
		return zero, ErrDenied
	}
	if q.PruneDeviceSessions(ctx, id(device)) != nil {
		return zero, ErrUnavailable
	}
	count, err := q.CountDeviceSessions(ctx, id(device))
	if err != nil {
		return zero, ErrUnavailable
	}
	if count >= 5 {
		if audit(ctx, q, p, "device.session_limited") != nil || tx.Commit(ctx) != nil {
			return zero, ErrUnavailable
		}
		return zero, ErrRate
	}
	stamp, err := q.DeviceDatabaseTime(ctx)
	if err != nil {
		return zero, ErrUnavailable
	}
	session, err := uuid.NewV7()
	if err != nil {
		return zero, ErrUnavailable
	}
	raw, err := s.signer.sign(p, session, stamp.Time)
	if err != nil {
		return zero, err
	}
	digest := sha256.Sum256([]byte(raw))
	expiry := stamp.Time.Add(15 * time.Minute)
	if q.InsertDeviceSession(ctx, control.InsertDeviceSessionParams{ID: id(session), DeviceID: id(device), TokenHash: digest[:], IssuedAt: stamp, ExpiresAt: pgtype.Timestamptz{Time: expiry, Valid: true}}) != nil {
		return zero, ErrUnavailable
	}
	if audit(ctx, q, p, "device.token_issued") != nil || tx.Commit(ctx) != nil {
		return zero, ErrUnavailable
	}
	return Access{raw, expiry}, nil
}

// Authenticate verifies purpose/algorithm/key version/lifetime AND current DB
// session/device binding on every call. Tenant suspension is NOT an identity
// revocation: batch admission must separately enforce store/plan/grace policy.
func (s *Service) Authenticate(ctx context.Context, raw string) (Principal, error) {
	return s.WithSession(ctx, raw, nil)
}

// WithSession holds the live tenant/store/device binding through a bounded core
// operation and its commit. It grants identity, NOT batch admission. Callbacks
// must enforce their own policy, never commit/rollback tx, and bound external I/O.
// External effects can survive a failed callback/commit; inspect them explicitly.
func (s *Service) WithSession(ctx context.Context, raw string, operation func(pgx.Tx, Principal) error) (Principal, error) {
	zero := Principal{}
	claimed, session, err := s.signer.verify(raw)
	if err != nil {
		return zero, err
	}
	// Live checks and post-lock quota reads need fresh statement snapshots,
	// independent of a connection/role's default transaction isolation.
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return zero, ErrUnavailable
	}
	defer func() { _ = tx.Rollback(ctx) }()
	live, _, err := s.lock(ctx, tx, claimed.device)
	if err != nil {
		return zero, err
	}
	if live != claimed {
		return zero, ErrDenied
	}
	hash := sha256.Sum256([]byte(raw))
	valid, err := control.New(tx).ValidDeviceSession(ctx, control.ValidDeviceSessionParams{ID: id(session), DeviceID: id(live.device), TokenHash: hash[:]})
	if err != nil {
		return zero, ErrUnavailable
	}
	if !valid {
		return zero, ErrDenied
	}
	if operation != nil {
		if err = operation(tx, live); err != nil {
			return zero, err
		}
		// Do not acknowledge an external operation using an expired session.
		valid, err = control.New(tx).ValidDeviceSession(ctx, control.ValidDeviceSessionParams{ID: id(session), DeviceID: id(live.device), TokenHash: hash[:]})
		if err != nil || !valid {
			return zero, ErrUnavailable
		}
	}
	if tx.Commit(ctx) != nil {
		return zero, ErrUnavailable
	}
	return live, nil
}
