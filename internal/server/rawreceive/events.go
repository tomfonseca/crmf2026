package rawreceive

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"hash"
	"io"
	"log/slog"
	"math"
	"time"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/server/db/control"
	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// eventResult uses a closed vocabulary, never error strings or caller text.
func eventResult(err error, detail string) (string, string) {
	if err == nil {
		return "ok", "ok"
	}
	switch detail {
	case "hash_mismatch", "size_mismatch", "window_invalid", "policy_denied":
		return "refused", detail
	case "storage_uncertain":
		return "error", detail
	}
	switch {
	case errors.Is(err, ErrInvalid):
		return "refused", "invalid"
	case errors.Is(err, ErrDenied):
		return "refused", "policy_denied"
	case errors.Is(err, deviceauth.ErrDenied):
		return "refused", "denied"
	case errors.Is(err, ErrConflict):
		return "refused", "conflict"
	case errors.Is(err, ErrNotFound):
		return "refused", "not_found"
	default:
		return "error", "internal"
	}
}

func eventUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: id != uuid.Nil} }

// record runs only after business transactions have returned (commit/rollback).
// Reauthentication resolves trusted ownership, never accepting caller identity.
// Its bounded detached context permits recording after an operation timeout.
// Unknown/expired identities cannot create events; no secrets/errors are logged.
func (s *Service) record(ctx context.Context, token, step string, started time.Time, err error, detail string, requestID, receptionID uuid.UUID) {
	duration := max(int64(0), min(time.Since(started).Milliseconds(), int64(math.MaxInt32)))
	outcome, code := eventResult(err, detail)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	_, writeErr := s.auth.WithSession(ctx, token, func(tx pgx.Tx, p deviceauth.Principal) error {
		return control.New(tx).InsertRawEvent(ctx, control.InsertRawEventParams{
			TenantID: eventUUID(p.TenantID()), StoreID: eventUUID(p.StoreID()), DeviceID: eventUUID(p.DeviceID()),
			RequestID: eventUUID(requestID), ReceptionID: eventUUID(receptionID), Step: step, Outcome: outcome, Code: code, DurationMs: int32(duration),
		})
	})
	if writeErr != nil {
		slog.Warn("raw reception event not recorded")
	}
}

// Classify a denied window without changing or duplicating policy admission.
// All other policy refusals remain policy_denied. Never changes the returned error.
func (s *Service) policyEventCode(ctx context.Context, tx pgx.Tx, a batchmeta.Announcement) string {
	if a.Version == 2 {
		// The v1 day classifier cannot classify a plan-history delta window.
		return "policy_denied"
	}
	var day string
	if s.window != nil {
		day = s.window.Day
	} else {
		if e := tx.QueryRow(ctx, `SELECT ((statement_timestamp() AT TIME ZONE 'America/Sao_Paulo')::date - CASE WHEN $1::text='cold' THEN 1 ELSE 0 END)::text`, a.Track).Scan(&day); e != nil {
			return "policy_denied"
		}
	}
	if a.WindowFrom != day || a.WindowTo != day {
		return "window_invalid"
	}
	return "policy_denied"
}

// Observe the exact stream consumed by Put; never pre-read or retry a body.
// Only a clean EOF or a proven oversize permits a mismatch classification.
// Storage/read/cancellation errors otherwise remain storage_uncertain.
type observedBody struct {
	r      io.Reader
	h      hash.Hash
	n      int64
	eof    bool
	failed bool
}

func observeBody(r io.Reader) *observedBody { return &observedBody{r: r, h: sha256.New()} }
func (r *observedBody) Read(p []byte) (int, error) {
	n, e := r.r.Read(p)
	_, _ = r.h.Write(p[:n])
	r.n += int64(n)
	r.eof = r.eof || errors.Is(e, io.EOF)
	r.failed = r.failed || (e != nil && !errors.Is(e, io.EOF))
	return n, e
}
func (r *observedBody) code(ctx context.Context, size int64, digest string) string {
	if ctx.Err() != nil || r.failed {
		return "storage_uncertain"
	}
	if r.n > size || (r.eof && r.n != size) {
		return "size_mismatch"
	}
	if r.eof && r.n == size && hex.EncodeToString(r.h.Sum(nil)) != digest {
		return "hash_mismatch"
	}
	return "storage_uncertain"
}
