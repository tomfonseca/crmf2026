//go:build integration

// Package ledgerexperiment is a scratch-PostgreSQL experiment, NOT a production
// registry or application permit. Compiled only with integration; New refuses
// normal endpoints/roles. All inputs/effects in its tests are synthetic.
package ledgerexperiment

import (
	"context"
	"errors"
	"regexp"
	"time"

	"github.com/crmf/crmf/internal/readgeneration"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInvalid     = errors.New("generation experiment descriptors invalid")
	ErrDenied      = errors.New("generation experiment binding denied")
	ErrConflict    = errors.New("generation experiment identity conflict")
	ErrUnavailable = errors.New("generation experiment unavailable")
	ErrUncertain   = errors.New("generation experiment commit unconfirmed; preserve state and inspect explicitly")
	ErrUnconfirmed = errors.New("generation experiment record not confirmed")
	ErrWork        = errors.New("generation experiment work failed")
	ErrStale       = errors.New("generation experiment observation superseded")
)

type Ledger struct{ pool *pgxpool.Pool }

// WorkTx exposes SQL to TRUSTED in-process fixture work, never to a request.
// No external effects, COMMIT, ROLLBACK or session/role manipulation are allowed.
// This is a transaction-composition seam, NOT a sandbox for hostile callbacks.
type WorkTx interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}
type Work func(context.Context, WorkTx) error

// Result is returned only after a confirmed commit (or positive Inspect).
// Replay means this descriptor/work transaction was previously recorded, not
// that it is the latest view, that source bytes were checked, or coverage exists.
type Result struct {
	ID       uuid.UUID
	Sequence uint64
	Digest   [32]byte
	Replay   bool
}

var socketPattern = regexp.MustCompile(`^/tmp/crmf-generation-ledger-[A-Za-z0-9]{8}/socket$`)

const guardSQL = `SELECT current_database()='crmf_generation_ledger_fixture'
 AND current_setting('cluster_name')='crmf-generation-ledger-fixture-v1'
 AND session_user='crmf_generation_lab_runtime' AND current_user='crmf_generation_lab_runtime'
 AND NOT(rolsuper OR rolcreatedb OR rolcreaterole OR rolinherit OR rolreplication OR rolbypassrls)
 AND NOT EXISTS(SELECT 1 FROM pg_catalog.pg_auth_members WHERE member=r.oid)
 FROM pg_catalog.pg_roles r WHERE rolname=current_user`

func New(ctx context.Context, pool *pgxpool.Pool) (*Ledger, error) {
	if pool == nil || ctx.Err() != nil {
		return nil, ErrUnavailable
	}
	c := pool.Config().ConnConfig
	if !socketPattern.MatchString(c.Host) || c.Port != 55432 || c.Database != "crmf_generation_ledger_fixture" {
		return nil, ErrUnavailable
	}
	bounded, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var ok bool
	if pool.QueryRow(bounded, guardSQL).Scan(&ok) != nil || !ok {
		return nil, ErrUnavailable
	}
	return &Ledger{pool: pool}, nil
}

// Execute composes metadata with trusted synthetic SQL work in ONE transaction.
// Expected binding is server-side context, not authority derived from a manifest.
// Lab authorities are fixture seeds, NOT live control-plane authorization.
// No retry, migration, identity adoption, snapshot/Parquet or billing validation.
func (l *Ledger) Execute(ctx context.Context, expected readgeneration.Binding, m readgeneration.Manifest, o []readgeneration.ObservedPart, work Work) (Result, error) {
	zero := Result{}
	if l == nil || l.pool == nil || ctx.Err() != nil {
		return zero, ErrUnavailable
	}
	inspection, err := readgeneration.InspectDescriptors(m, o)
	if err != nil || work == nil {
		return zero, ErrInvalid
	}
	if expected != m.Binding {
		return zero, ErrDenied
	}
	bounded, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	tx, err := l.pool.BeginTx(bounded, pgx.TxOptions{})
	if err != nil {
		return zero, ErrUnavailable
	}
	defer rollback(tx)
	if _, err = tx.Exec(bounded, "SET LOCAL statement_timeout='1500ms'; SET LOCAL lock_timeout='100ms'"); err != nil {
		return zero, ErrUnavailable
	}
	var ok bool
	if tx.QueryRow(bounded, guardSQL).Scan(&ok) != nil || !ok {
		return zero, ErrUnavailable
	}
	var device uuid.UUID
	err = tx.QueryRow(bounded, "SELECT device_id FROM generation_lab.authorities WHERE tenant_id=$1 AND store_id=$2 FOR UPDATE", expected.TenantID, expected.StoreID).Scan(&device)
	if errors.Is(err, pgx.ErrNoRows) {
		return zero, ErrDenied
	}
	if err != nil {
		return zero, ErrUnavailable
	}
	if device != expected.DeviceID {
		return zero, ErrDenied
	}
	existing, found, err := readRecord(bounded, tx, expected, m.ID)
	if err != nil {
		return zero, err
	}
	if found {
		if existing.Sequence != m.Sequence || existing.Digest != inspection.Digest {
			return zero, ErrConflict
		}
		if tx.Commit(bounded) != nil {
			return zero, ErrUncertain
		}
		existing.Replay = true
		return existing, nil
	}
	var used bool
	if tx.QueryRow(bounded, "SELECT EXISTS(SELECT 1 FROM generation_lab.records WHERE tenant_id=$1 AND store_id=$2 AND device_id=$3 AND sequence=$4)", expected.TenantID, expected.StoreID, expected.DeviceID, int64(m.Sequence)).Scan(&used) != nil {
		return zero, ErrUnavailable
	}
	if used {
		return zero, ErrConflict
	}
	var headDevice uuid.UUID
	var headSequence int64
	err = tx.QueryRow(bounded, "SELECT device_id,sequence FROM generation_lab.heads WHERE tenant_id=$1 AND store_id=$2", expected.TenantID, expected.StoreID).Scan(&headDevice, &headSequence)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return zero, ErrUnavailable
	}
	if err == nil && headDevice == expected.DeviceID && m.Sequence <= uint64(headSequence) {
		return zero, ErrStale
	}
	if _, err = tx.Exec(bounded, "INSERT INTO generation_lab.heads(tenant_id,store_id,device_id,sequence) VALUES($1,$2,$3,$4) ON CONFLICT(tenant_id,store_id) DO UPDATE SET device_id=excluded.device_id,sequence=excluded.sequence", expected.TenantID, expected.StoreID, expected.DeviceID, int64(m.Sequence)); err != nil {
		return zero, ErrUnavailable
	}
	if _, err = tx.Exec(bounded, "INSERT INTO generation_lab.records(tenant_id,store_id,device_id,generation_id,sequence,digest) VALUES($1,$2,$3,$4,$5,$6)", expected.TenantID, expected.StoreID, expected.DeviceID, m.ID, int64(m.Sequence), inspection.Digest[:]); err != nil {
		return zero, ErrUnavailable
	}
	if err = work(bounded, tx); err != nil {
		return zero, ErrWork
	}
	if tx.Commit(bounded) != nil {
		return zero, ErrUncertain
	}
	return Result{ID: m.ID, Sequence: m.Sequence, Digest: inspection.Digest}, nil
}

// Inspect is a positive-only query of COMMITTED lab metadata in this statement's
// view. A negative/error is not permission to retry a write or discard local data.
// A positive result is not a session, current analytical coverage or live policy.
func (l *Ledger) Inspect(ctx context.Context, expected readgeneration.Binding, id uuid.UUID) (Result, error) {
	zero := Result{}
	if l == nil || l.pool == nil || ctx.Err() != nil {
		return zero, ErrUnavailable
	}
	if expected.TenantID == uuid.Nil || expected.StoreID == uuid.Nil || expected.DeviceID == uuid.Nil || id == uuid.Nil {
		return zero, ErrInvalid
	}
	bounded, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	// Join the fixture authority and record in the SAME statement snapshot.
	var result Result
	var seq int64
	var digest []byte
	err := l.pool.QueryRow(bounded, `SELECT r.generation_id,r.sequence,r.digest FROM generation_lab.records r
 JOIN generation_lab.authorities a USING(tenant_id,store_id)
 WHERE r.tenant_id=$1 AND r.store_id=$2 AND r.generation_id=$3 AND r.device_id=$4 AND a.device_id=$4 AND (`+guardSQL+`)`, expected.TenantID, expected.StoreID, id, expected.DeviceID).Scan(&result.ID, &seq, &digest)
	if errors.Is(err, pgx.ErrNoRows) {
		return zero, ErrUnconfirmed
	}
	if err != nil || seq < 1 || len(digest) != 32 {
		return zero, ErrUnavailable
	}
	result.Sequence = uint64(seq)
	copy(result.Digest[:], digest)
	return result, nil
}

func readRecord(ctx context.Context, tx pgx.Tx, b readgeneration.Binding, id uuid.UUID) (Result, bool, error) {
	var result Result
	var device uuid.UUID
	var seq int64
	var digest []byte
	err := tx.QueryRow(ctx, "SELECT generation_id,device_id,sequence,digest FROM generation_lab.records WHERE tenant_id=$1 AND store_id=$2 AND generation_id=$3", b.TenantID, b.StoreID, id).Scan(&result.ID, &device, &seq, &digest)
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{}, false, nil
	}
	if err != nil || seq < 1 || len(digest) != 32 {
		return Result{}, false, ErrUnavailable
	}
	if device != b.DeviceID {
		return Result{}, false, ErrConflict
	}
	result.Sequence = uint64(seq)
	copy(result.Digest[:], digest)
	return result, true, nil
}

func rollback(tx pgx.Tx) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = tx.Rollback(ctx)
}
