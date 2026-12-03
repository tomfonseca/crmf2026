package rawreceive

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/rawbatch"
	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const MaxInlineBytes int64 = 256 << 10

// Inline conserves the original bytes before invoking the tenant processor.
// The callback must atomically deduplicate by ref.BatchID in the tenant ledger:
// control and tenant databases cannot share a transaction. A retry after an
// uncertain processing commit therefore uses the SAME internal batch identity.
func (s *Service) Inline(ctx context.Context, token string, request uuid.UUID, metadata, input io.Reader, process func(context.Context, rawbatch.Reference, batchmeta.Announcement, []byte) error) (result rawprotocol.Processing, resultErr error) {
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	if e := s.charge(ctx, token); e != nil {
		return result, e
	}
	started := time.Now()
	var batch uuid.UUID
	defer func() { s.record(ctx, token, "inline", started, resultErr, "", request, batch) }()
	a, e := batchmeta.Decode(metadata)
	if e != nil || a.Version != 2 || a.Mode != "delta" || a.Size > MaxInlineBytes || request == uuid.Nil || input == nil || process == nil {
		return result, ErrInvalid
	}
	data, e := io.ReadAll(io.LimitReader(input, MaxInlineBytes+1))
	digest := sha256.Sum256(data)
	if e != nil || int64(len(data)) != a.Size || hex.EncodeToString(digest[:]) != a.SHA256 {
		return result, ErrInvalid
	}
	encoded, _ := json.Marshal(a)
	var r record
	_, e = s.auth.WithSession(ctx, token, func(tx pgx.Tx, p deviceauth.Principal) error {
		// Same admission/budget lock as legacy reservations, including concurrent keys.
		if e := s.policy(ctx, tx, p, a); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(731094106)`); e != nil {
			return ErrUncertain
		}
		var e error
		r, e = load(ctx, tx, p, request, true)
		if errors.Is(e, ErrNotFound) {
			var count, total int64
			if e = tx.QueryRow(ctx, `SELECT count(*),coalesce(sum(size_bytes),0)::bigint FROM core.raw_receptions`).Scan(&count, &total); e != nil {
				return ErrUncertain
			}
			if count >= maxReservations || a.Size > maxReservedBytes-total {
				return ErrLimit
			}
			batch, e = uuid.NewV7()
			if e != nil {
				return ErrUncertain
			}
			if _, e = tx.Exec(ctx, `INSERT INTO core.raw_receptions(id,tenant_id,store_id,device_id,request_id,announcement,size_bytes,sha256) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, batch, p.TenantID(), p.StoreID(), p.DeviceID(), request, encoded, a.Size, a.SHA256); e != nil {
				return ErrUncertain
			}
			r, e = load(ctx, tx, p, batch, false)
		}
		if e != nil {
			return e
		}
		batch = r.status.BatchID
		if r.status.Announcement != a {
			return ErrConflict
		}
		if r.status.State == "raw_received" {
			return s.verify(ctx, &r)
		}
		if r.status.State != "reserved" {
			return ErrConflict
		}
		// A filesystem write with a rolled-back registry remains an orphan, never
		// adopted/replaced. Put's no-replace semantics fail closed in that case.
		if _, e = s.raw.Put(ctx, r.ref, r.data, bytes.NewReader(data)); e != nil {
			return ErrUncertain
		}
		if e = transition(ctx, tx, batch, "reserved", "uploading"); e != nil {
			return e
		}
		if e = transition(ctx, tx, batch, "uploading", "raw_received"); e != nil {
			return e
		}
		r.status.State = "raw_received"
		return s.verify(ctx, &r)
	})
	if e != nil {
		return result, e
	}
	if e = process(ctx, r.ref, a, data); e != nil {
		return result, e
	}
	return rawprotocol.Processing{Receipt: r.status, Processed: true}, nil
}
