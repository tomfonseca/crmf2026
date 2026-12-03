// Package rawreceive authenticates and conserves opaque bytes. A receipt is NOT
// wire approval, Parquet validation, processing, coverage or permission to delete.
package rawreceive

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/rawbatch"
	"github.com/crmf/crmf/internal/server/app"
	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const MaxBytes int64 = 4 << 20
const maxReservedBytes int64 = 64 << 20
const maxReservations = 128

var (
	ErrInvalid   = errors.New("raw reception request invalid")
	ErrDenied    = errors.New("raw reception outside enabled policy")
	ErrNotFound  = errors.New("raw reception not found")
	ErrConflict  = errors.New("raw reception already reserved or attempted; inspect explicitly")
	ErrLimit     = errors.New("raw reception budget exhausted; preserve sealed local batch")
	ErrUncertain = errors.New("raw reception unconfirmed; preserve sealed local batch and query explicitly; do not retry writes")
)

type Service struct {
	auth      *deviceauth.Service
	raw       *rawbatch.Store
	connector string
	window    *Window
}

// New is an explicit isolated capability, not runtime activation. connector is a
// single operator-selected metadata label, NOT an assertion of wire approval.
// The private Linux raw root and database must be dedicated to this registry.
func New(auth *deviceauth.Service, raw *rawbatch.Store, connector string) (*Service, error) {
	a := batchmeta.Announcement{Version: 1, Stream: "sales_items", Track: "hot", Size: 1, SHA256: "0000000000000000000000000000000000000000000000000000000000000000", WindowFrom: "2026-01-01", WindowTo: "2026-01-01", ConnectorVersion: connector}
	b, _ := json.Marshal(a)
	if _, e := batchmeta.Decode(bytes.NewReader(b)); e != nil || auth == nil || raw == nil {
		return nil, ErrInvalid
	}
	return &Service{auth: auth, raw: raw, connector: connector}, nil
}

type Status = rawprotocol.Status

type record struct {
	status Status
	ref    rawbatch.Reference
	data   rawbatch.Descriptor
}

// Every operation charges a persistent device budget BEFORE its business work.
// Failed policy/lookup/upload attempts cannot roll this charge back.
func (s *Service) charge(ctx context.Context, token string) error {
	_, e := s.auth.WithSession(ctx, token, func(tx pgx.Tx, p deviceauth.Principal) error {
		var n int
		e := tx.QueryRow(ctx, `INSERT INTO core.raw_reception_attempts(device_id,window_start,attempts)
   VALUES($1,statement_timestamp(),1) ON CONFLICT(device_id) DO UPDATE SET
   window_start=CASE WHEN raw_reception_attempts.window_start<=statement_timestamp()-interval '1 minute' THEN statement_timestamp() ELSE raw_reception_attempts.window_start END,
   attempts=CASE WHEN raw_reception_attempts.window_start<=statement_timestamp()-interval '1 minute' THEN 1 ELSE raw_reception_attempts.attempts+1 END
   WHERE raw_reception_attempts.window_start<=statement_timestamp()-interval '1 minute' OR raw_reception_attempts.attempts<120 RETURNING attempts`, p.DeviceID()).Scan(&n)
		if errors.Is(e, pgx.ErrNoRows) {
			return ErrLimit
		}
		if e != nil {
			return ErrUncertain
		}
		return nil
	})
	return e
}

// Conservative initial profile: active/trialing only, ready tenant, active SP
// store, core module, one civil day: hot=today, cold=yesterday. No historical
// lookback, past_due grace, billing assumption or incomplete rule is invented.
func (s *Service) policy(ctx context.Context, tx pgx.Tx, p deviceauth.Principal, a batchmeta.Announcement) error {
	if a.Version == 2 {
		return s.deltaPolicy(ctx, tx, p, a)
	}
	if a.Version != 1 {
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
	var subscription, store, zone, today, yesterday string
	e = tx.QueryRow(ctx, `SELECT sub.status,st.status,st.timezone,
 (statement_timestamp() AT TIME ZONE 'America/Sao_Paulo')::date::text,
 ((statement_timestamp() AT TIME ZONE 'America/Sao_Paulo')::date-1)::text
 FROM core.subscriptions sub JOIN core.stores st ON st.tenant_id=sub.tenant_id WHERE sub.tenant_id=$1 AND st.id=$2`, p.TenantID(), p.StoreID()).Scan(&subscription, &store, &zone, &today, &yesterday)
	if e != nil {
		return ErrUncertain
	}
	if (subscription != "active" && subscription != "trialing") || store != "active" || zone != "America/Sao_Paulo" {
		return ErrDenied
	}
	day := today
	if a.Track == "cold" {
		day = yesterday
	}
	// The immutable paired enrollment is mandatory even for the default window.
	var bound bool
	if tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM core.device_enrollments WHERE id=$1 AND tenant_id=$2 AND store_id=$3 AND status='paired' AND source_store>0)`, p.DeviceID(), p.TenantID(), p.StoreID()).Scan(&bound) != nil {
		return ErrUncertain
	}
	if !bound {
		return ErrDenied
	}
	if s.window != nil {
		if s.window.DeviceID != p.DeviceID() || s.window.TenantID != p.TenantID() || s.window.StoreID != p.StoreID() || s.window.Track != a.Track {
			return ErrDenied
		}
		day = s.window.Day
	}
	if a.WindowFrom != day || a.WindowTo != day || a.ConnectorVersion != s.connector || a.Size > MaxBytes {
		return ErrDenied
	}
	return nil
}

// Reserve consumes no payload. RequestID must be persisted by the caller BEFORE
// sending. A lost response is resolved with ByRequest, never automatic POST replay.
func (s *Service) Reserve(ctx context.Context, token string, requestID uuid.UUID, input io.Reader) (result Status, resultErr error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var zero Status
	if e := s.charge(ctx, token); e != nil {
		return zero, e
	}
	started := time.Now()
	var detail string
	defer func() { s.record(ctx, token, "reserve", started, resultErr, detail, requestID, result.BatchID) }()
	a, e := batchmeta.Decode(input)
	if e != nil || requestID == uuid.Nil {
		return zero, ErrInvalid
	}
	encoded, _ := json.Marshal(a)
	batchID, e := uuid.NewV7()
	if e != nil {
		return zero, ErrUncertain
	}
	principal, e := s.auth.WithSession(ctx, token, func(tx pgx.Tx, p deviceauth.Principal) error {
		if e := s.policy(ctx, tx, p, a); e != nil {
			if errors.Is(e, ErrDenied) {
				detail = s.policyEventCode(ctx, tx, a)
			}
			return e
		}
		// All reservations count forever, including incomplete ones. No expiry,
		// automatic cleanup, reclaim or optimistic filesystem-space assertion.
		if _, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(731094106)`); e != nil {
			return ErrUncertain
		}
		var exists bool
		if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM core.raw_receptions WHERE device_id=$1 AND request_id=$2)`, p.DeviceID(), requestID).Scan(&exists); e != nil {
			return ErrUncertain
		}
		if exists {
			return ErrConflict
		}
		var count, total int64
		if e := tx.QueryRow(ctx, `SELECT count(*),coalesce(sum(size_bytes),0)::bigint FROM core.raw_receptions`).Scan(&count, &total); e != nil {
			return ErrUncertain
		}
		if count >= maxReservations || a.Size > maxReservedBytes-total {
			return ErrLimit
		}
		_, e := tx.Exec(ctx, `INSERT INTO core.raw_receptions(id,tenant_id,store_id,device_id,request_id,announcement,size_bytes,sha256) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, batchID, p.TenantID(), p.StoreID(), p.DeviceID(), requestID, encoded, a.Size, a.SHA256)
		if e != nil {
			return ErrUncertain
		}
		return nil
	})
	if e != nil {
		return zero, e
	}
	return Status{Identity: rawprotocol.Identity{DeviceID: principal.DeviceID(), TenantID: principal.TenantID(), StoreID: principal.StoreID()}, BatchID: batchID, RequestID: requestID, State: "reserved", Announcement: a, RawOnly: true}, nil
}

func load(ctx context.Context, tx pgx.Tx, p deviceauth.Principal, id uuid.UUID, byRequest bool) (record, error) {
	var r record
	var encoded []byte
	query := `SELECT id,request_id,state,announcement,size_bytes,sha256 FROM core.raw_receptions WHERE tenant_id=$1 AND store_id=$2 AND device_id=$3 AND id=$4 FOR UPDATE`
	if byRequest {
		query = `SELECT id,request_id,state,announcement,size_bytes,sha256 FROM core.raw_receptions WHERE tenant_id=$1 AND store_id=$2 AND device_id=$3 AND request_id=$4 FOR UPDATE`
	}
	e := tx.QueryRow(ctx, query, p.TenantID(), p.StoreID(), p.DeviceID(), id).Scan(&r.status.BatchID, &r.status.RequestID, &r.status.State, &encoded, &r.data.Size, &r.data.SHA256)
	if errors.Is(e, pgx.ErrNoRows) {
		return record{}, ErrNotFound
	}
	if e != nil {
		return record{}, ErrUncertain
	}
	r.status.Announcement, e = batchmeta.Decode(bytes.NewReader(encoded))
	if e != nil || r.status.Announcement.Size != r.data.Size || r.status.Announcement.SHA256 != r.data.SHA256 {
		return record{}, ErrUncertain
	}
	r.ref = rawbatch.Reference{TenantID: p.TenantID(), StoreID: p.StoreID(), DeviceID: p.DeviceID(), BatchID: r.status.BatchID}
	r.status.Identity = rawprotocol.Identity{DeviceID: p.DeviceID(), TenantID: p.TenantID(), StoreID: p.StoreID()}
	r.status.RawOnly = true
	return r, nil
}
func (s *Service) verify(ctx context.Context, r *record) error {
	receipt, e := s.raw.Inspect(ctx, r.ref)
	if errors.Is(e, rawbatch.ErrNotFound) && r.status.State != "raw_received" {
		return nil
	}
	if e != nil || receipt.Data != r.data {
		return ErrUncertain
	}
	if r.status.State == "reserved" {
		return ErrUncertain
	} // Never adopt file/DB rollback.
	r.status.RawVerified = true
	return nil
}
func transition(ctx context.Context, tx pgx.Tx, id uuid.UUID, from, to string) error {
	tag, e := tx.Exec(ctx, `UPDATE core.raw_receptions SET state=$3 WHERE id=$1 AND state=$2`, id, from, to)
	if e != nil || tag.RowsAffected() != 1 {
		return ErrUncertain
	}
	return nil
}

// Inspect is live-device authenticated but does not require billing admission:
// pausing a plan must not hide an already conserved batch. Missing bytes while
// uploading do not authorize replay. Every positive result rehashes the file.
func (s *Service) Inspect(ctx context.Context, token string, id uuid.UUID, byRequest bool) (result Status, resultErr error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var zero Status
	var r record
	if e := s.charge(ctx, token); e != nil {
		return zero, e
	}
	started := time.Now()
	defer func() {
		requestID, receptionID := r.status.RequestID, id
		if byRequest {
			requestID, receptionID = id, r.status.BatchID
		}
		s.record(ctx, token, "inspect", started, resultErr, "", requestID, receptionID)
	}()
	if id == uuid.Nil {
		return zero, ErrInvalid
	}
	_, e := s.auth.WithSession(ctx, token, func(tx pgx.Tx, p deviceauth.Principal) error {
		var e error
		r, e = load(ctx, tx, p, id, byRequest)
		if e != nil {
			return e
		}
		return s.verify(ctx, &r)
	})
	if e != nil {
		return zero, e
	}
	return r.status, nil
}

// Upload is ONE attempt. Persist uploading before any source/body I/O. Failed or
// uncertain attempts never revert to reserved. Keep the sealed local payload.
// A native HTTP ingress MUST also impose read deadlines; context alone cannot
// interrupt an arbitrary io.Reader. No replacement, range resume or body retry.
func (s *Service) Upload(ctx context.Context, token string, id uuid.UUID, input io.Reader) (result Status, resultErr error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var zero Status
	if e := s.charge(ctx, token); e != nil {
		return zero, e
	}
	started := time.Now()
	var detail string
	var requestID uuid.UUID
	defer func() { s.record(ctx, token, "upload", started, resultErr, detail, requestID, id) }()
	if id == uuid.Nil || input == nil {
		return zero, ErrInvalid
	}
	_, e := s.auth.WithSession(ctx, token, func(tx pgx.Tx, p deviceauth.Principal) error {
		r, e := load(ctx, tx, p, id, false)
		if e != nil {
			return e
		}
		requestID = r.status.RequestID
		if r.status.State != "reserved" {
			return ErrConflict
		}
		if e = s.policy(ctx, tx, p, r.status.Announcement); e != nil {
			if errors.Is(e, ErrDenied) {
				detail = s.policyEventCode(ctx, tx, r.status.Announcement)
			}
			return e
		}
		if e = s.verify(ctx, &r); e != nil {
			return e
		}
		return transition(ctx, tx, id, "reserved", "uploading")
	})
	if e != nil {
		return zero, e
	}
	var r record
	_, e = s.auth.WithSession(ctx, token, func(tx pgx.Tx, p deviceauth.Principal) error {
		var e error
		r, e = load(ctx, tx, p, id, false)
		if e != nil {
			return e
		}
		if r.status.State != "uploading" {
			return ErrConflict
		}
		if e = s.policy(ctx, tx, p, r.status.Announcement); e != nil {
			if errors.Is(e, ErrDenied) {
				detail = s.policyEventCode(ctx, tx, r.status.Announcement)
			}
			return e
		}
		body := observeBody(input)
		if _, e = s.raw.Put(ctx, r.ref, r.data, body); e != nil {
			detail = body.code(ctx, r.data.Size, r.data.SHA256)
			return ErrUncertain
		}
		if e = s.verify(ctx, &r); e != nil || !r.status.RawVerified {
			return ErrUncertain
		}
		return transition(ctx, tx, id, "uploading", "raw_received")
	})
	if e != nil {
		return zero, e
	}
	r.status.State = "raw_received"
	return r.status, nil
}

// Complete explicitly reconciles a sealed receipt after a failed/unknown DB
// acknowledgement. It never uploads, adopts an orphan or restarts extraction.
func (s *Service) Complete(ctx context.Context, token string, id uuid.UUID) (result Status, resultErr error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var zero Status
	var r record
	if e := s.charge(ctx, token); e != nil {
		return zero, e
	}
	started := time.Now()
	var detail string
	defer func() { s.record(ctx, token, "complete", started, resultErr, detail, r.status.RequestID, id) }()
	if id == uuid.Nil {
		return zero, ErrInvalid
	}
	_, e := s.auth.WithSession(ctx, token, func(tx pgx.Tx, p deviceauth.Principal) error {
		var e error
		r, e = load(ctx, tx, p, id, false)
		if e != nil {
			return e
		}
		if r.status.State != "uploading" && r.status.State != "raw_received" {
			return ErrConflict
		}
		if e = s.policy(ctx, tx, p, r.status.Announcement); e != nil {
			if errors.Is(e, ErrDenied) {
				detail = s.policyEventCode(ctx, tx, r.status.Announcement)
			}
			return e
		}
		if e = s.verify(ctx, &r); e != nil || !r.status.RawVerified {
			return ErrUncertain
		}
		if r.status.State == "raw_received" {
			return nil
		}
		return transition(ctx, tx, id, "uploading", "raw_received")
	})
	if e != nil {
		return zero, e
	}
	r.status.State = "raw_received"
	return r.status, nil
}
