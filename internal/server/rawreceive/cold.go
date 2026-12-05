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
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const HistoryColdCapability = "history-cold-v1"

type ColdService struct {
	base *Service
	pool *pgxpool.Pool
}
type ColdPartReceipt struct {
	Day        string `json:"day"`
	Generation string `json:"generation"`
	Part       int    `json:"part"`
	State      string `json:"state"`
}
type ColdReceipt struct {
	State      string                    `json:"state"`
	Reason     string                    `json:"reason,omitempty"`
	Validation *rawsales.ValidationIssue `json:"validation,omitempty"`
}
type ColdPart struct {
	Reference    rawbatch.Reference
	Announcement batchmeta.Announcement
	Data         []byte
}

func NewCold(base *Service, pool *pgxpool.Pool) (*ColdService, error) {
	if base == nil || pool == nil {
		return nil, ErrInvalid
	}
	return &ColdService{base, pool}, nil
}

// Receive authenticates before conserving immutable bytes. The cold registry,
// retries and queue are independent of hot reservations. Files are never adopted
// after an uncertain control rollback (the raw store remains no-replace).
func (s *ColdService) Receive(ctx context.Context, token string, request uuid.UUID, a batchmeta.Announcement, input io.Reader) (out ColdPartReceipt, resultErr error) {
	if a.Version != 3 || request == uuid.Nil || input == nil {
		return out, ErrInvalid
	}
	encoded, _ := json.Marshal(a)
	if _, e := batchmeta.Decode(bytes.NewReader(encoded)); e != nil {
		return out, ErrInvalid
	}
	if e := s.charge(ctx, token); e != nil {
		return out, e
	}
	defer func() {
		if resultErr == nil {
			return
		}
		outcome := "error"
		if errors.Is(resultErr, ErrConflict) {
			outcome = "conflict"
		} else if errors.Is(resultErr, ErrInvalid) {
			outcome = "invalid"
		}
		event, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_, _ = s.base.auth.WithSession(event, token, func(tx pgx.Tx, p deviceauth.Principal) error {
			_, e := tx.Exec(event, `INSERT INTO core.cold_reception_events(device_id,generation,outcome) VALUES($1,$2,$3)`, p.DeviceID(), a.Generation, outcome)
			return e
		})
	}()
	data, e := io.ReadAll(io.LimitReader(input, MaxInlineBytes+1))
	hash := sha256.Sum256(data)
	if e != nil || int64(len(data)) != a.Size || hex.EncodeToString(hash[:]) != a.SHA256 {
		return out, ErrInvalid
	}
	_, e = s.base.auth.WithSession(ctx, token, func(tx pgx.Tx, p deviceauth.Principal) error {
		// Reuse plan/binding/history admission, not delta semantics or hot budgets.
		if e := s.base.deltaPolicy(ctx, tx, p, a); e != nil {
			return e
		}
		var ready bool
		if e := tx.QueryRow(ctx, `SELECT schema_version>=5 FROM core.tenants WHERE id=$1`, p.TenantID()).Scan(&ready); e != nil {
			return e
		}
		if !ready {
			return ErrDenied
		}
		if _, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,16))`, p.DeviceID().String()); e != nil {
			return e
		}
		// Immutable generation manifest excludes only per-part attributes.
		manifest := a
		manifest.Part = 0
		manifest.RowCount = 0
		manifest.Size = 0
		manifest.SHA256 = ""
		m, _ := json.Marshal(manifest)
		_, e := tx.Exec(ctx, `INSERT INTO core.cold_generations(device_id,tenant_id,store_id,day,generation,announcement) VALUES($1,$2,$3,$4::date,$5,$6) ON CONFLICT DO NOTHING`, p.DeviceID(), p.TenantID(), p.StoreID(), a.WindowFrom, a.Generation, m)
		if e != nil {
			return e
		}
		var same bool
		if e = tx.QueryRow(ctx, `SELECT announcement=$4::jsonb FROM core.cold_generations WHERE device_id=$1 AND day=$2::date AND generation=$3 FOR UPDATE`, p.DeviceID(), a.WindowFrom, a.Generation, m).Scan(&same); e != nil {
			return e
		}
		if !same {
			return ErrConflict
		}
		var old []byte
		e = tx.QueryRow(ctx, `SELECT announcement FROM core.cold_parts WHERE device_id=$1 AND day=$2::date AND generation=$3 AND part=$4`, p.DeviceID(), a.WindowFrom, a.Generation, a.Part).Scan(&old)
		if e == nil {
			var saved batchmeta.Announcement
			if json.Unmarshal(old, &saved) != nil || saved != a {
				return ErrConflict
			}
			return nil
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		var count int
		if e = tx.QueryRow(ctx, `SELECT count(*) FROM core.cold_generations WHERE device_id=$1 AND state='pending'`, p.DeviceID()).Scan(&count); e != nil {
			return e
		}
		if count > 32 {
			return ErrLimit
		}
		// Check request binding before filesystem I/O; a different part cannot steal it.
		var receivedRows, receivedBytes int64
		if e = tx.QueryRow(ctx, `SELECT coalesce(sum((announcement->>'row_count')::bigint),0),coalesce(sum((announcement->>'size_bytes')::bigint),0) FROM core.cold_parts WHERE device_id=$1 AND day=$2::date AND generation=$3`, p.DeviceID(), a.WindowFrom, a.Generation).Scan(&receivedRows, &receivedBytes); e != nil {
			return e
		}
		if receivedRows+a.RowCount > a.DayRows {
			return ErrConflict
		}
		if receivedBytes+a.Size > batchmeta.MaxBytes {
			return ErrLimit
		}
		var used bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM core.cold_parts WHERE device_id=$1 AND request_id=$2)`, p.DeviceID(), request).Scan(&used); e != nil {
			return e
		}
		if used {
			return ErrConflict
		}
		batch, e := uuid.NewV7()
		if e != nil {
			return e
		}
		ref := rawbatch.Reference{TenantID: p.TenantID(), StoreID: p.StoreID(), DeviceID: p.DeviceID(), BatchID: batch}
		if _, e = s.base.raw.Put(ctx, ref, rawbatch.Descriptor{Size: a.Size, SHA256: a.SHA256}, bytes.NewReader(data)); e != nil {
			return ErrUncertain
		}
		_, e = tx.Exec(ctx, `INSERT INTO core.cold_parts(device_id,day,generation,part,batch_id,request_id,announcement) VALUES($1,$2::date,$3,$4,$5,$6,$7)`, p.DeviceID(), a.WindowFrom, a.Generation, a.Part, batch, request, encoded)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `INSERT INTO core.cold_reception_events(device_id,generation,outcome) VALUES($1,$2,'received')`, p.DeviceID(), a.Generation)
		return e
	})
	if e != nil {
		return out, e
	}
	return ColdPartReceipt{a.WindowFrom, a.Generation, a.Part, "received"}, nil
}

// Receipt is read-only: it never applies, retries or changes a generation.
func (s *ColdService) Receipt(ctx context.Context, token, day, generation string) (out ColdReceipt, e error) {
	if t, e := time.Parse("2006-01-02", day); e != nil || t.Format("2006-01-02") != day {
		return out, ErrInvalid
	}
	if id, e := uuid.Parse(generation); e != nil || id.Version() != 7 || id.String() != generation {
		return out, ErrInvalid
	}
	_, e = s.base.auth.WithSession(ctx, token, func(tx pgx.Tx, p deviceauth.Principal) error {
		err := tx.QueryRow(ctx, `SELECT state,coalesce(reason,''),validation FROM core.cold_generations WHERE tenant_id=$1 AND store_id=$2 AND device_id=$3 AND day=$4::date AND generation=$5`, p.TenantID(), p.StoreID(), p.DeviceID(), day, generation).Scan(&out.State, &out.Reason, &out.Validation)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
	return out, e
}

// WorkOne claims only a complete generation. A transaction spans the tenant
// callback so crashes retry the same generation; the tenant ledger deduplicates
// an analytical commit whose control acknowledgement was lost.
func (s *ColdService) WorkOne(ctx context.Context, apply func(context.Context, []ColdPart, string, []uuid.UUID) (ColdReceipt, error)) (resultErr error) {
	tx, e := s.pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var ref rawbatch.Reference
	var day, generation, today string
	defer func() {
		if resultErr == nil || generation == "" {
			return
		}
		_ = tx.Rollback(context.Background())
		retry, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_, _ = s.pool.Exec(retry, `UPDATE core.cold_generations SET attempts=attempts+1,next_attempt_at=clock_timestamp()+least(300,power(2,least(attempts,8)))*interval '1 second' WHERE device_id=$1 AND day=$2::date AND generation=$3 AND state='pending'`, ref.DeviceID, day, generation)
	}()
	e = tx.QueryRow(ctx, `SELECT g.tenant_id,g.store_id,g.device_id,g.day::text,g.generation::text,(clock_timestamp() AT TIME ZONE st.timezone)::date::text
 FROM core.cold_generations g JOIN core.stores st ON st.id=g.store_id
 WHERE g.state='pending' AND g.next_attempt_at<=clock_timestamp() AND (SELECT count(*) FROM core.cold_parts p WHERE p.device_id=g.device_id AND p.day=g.day AND p.generation=g.generation)=(g.announcement->>'parts')::int
 ORDER BY g.created_at FOR UPDATE OF g SKIP LOCKED LIMIT 1`).Scan(&ref.TenantID, &ref.StoreID, &ref.DeviceID, &day, &generation, &today)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	rows, e := tx.Query(ctx, `SELECT batch_id,announcement FROM core.cold_parts WHERE device_id=$1 AND day=$2::date AND generation=$3 ORDER BY part`, ref.DeviceID, day, generation)
	if e != nil {
		return e
	}
	parts := []ColdPart{}
	for rows.Next() {
		p := ColdPart{Reference: ref}
		var a []byte
		if e = rows.Scan(&p.Reference.BatchID, &a); e != nil {
			break
		}
		if e = json.Unmarshal(a, &p.Announcement); e != nil {
			break
		}
		parts = append(parts, p)
	}
	rows.Close()
	if e != nil {
		return e
	}
	if e = rows.Err(); e != nil {
		return e
	}
	hot := []uuid.UUID{}
	hr, e := tx.Query(ctx, `SELECT id FROM core.raw_receptions WHERE tenant_id=$1 AND store_id=$2 AND state='raw_received' AND announcement->>'track'='hot' AND announcement->>'window_from'<=$3 AND announcement->>'window_to'>=$3`, ref.TenantID, ref.StoreID, day)
	if e != nil {
		return e
	}
	for hr.Next() {
		var id uuid.UUID
		if e = hr.Scan(&id); e != nil {
			break
		}
		hot = append(hot, id)
	}
	hr.Close()
	if e != nil {
		return e
	}
	if e = hr.Err(); e != nil {
		return e
	}
	for i := range parts {
		parts[i].Data, e = s.base.raw.ReadVerified(ctx, parts[i].Reference)
		if e != nil {
			return e
		}
	}
	result, e := apply(ctx, parts, today, hot)
	if e != nil {
		return e
	}
	if result.State == "pending" {
		return nil
	}
	_, e = tx.Exec(ctx, `UPDATE core.cold_generations SET state=$4,reason=nullif($5,''),validation=$6,finished_at=statement_timestamp() WHERE device_id=$1 AND day=$2::date AND generation=$3`, ref.DeviceID, day, generation, result.State, result.Reason, result.Validation)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO core.cold_reception_events(device_id,generation,outcome) VALUES($1,$2,$3)`, ref.DeviceID, generation, result.State)
	if e != nil {
		return e
	}
	return tx.Commit(ctx)
}
