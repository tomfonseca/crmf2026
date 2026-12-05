package spool

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/google/uuid"
	"github.com/parquet-go/parquet-go"
	"github.com/parquet-go/parquet-go/compress/zstd"
)

// StageSyncBatch commits a fully read page, its immutable request and checkpoint
// intent as ONE local unit. No ERP/network operation belongs inside this unit.
// Cancellation closes admission, not an admitted write. The catalogue exposes
// either nothing or ready+pending+intent in a single SQLite commit, never reading
// or ready-without-intent. A genuinely uncertain I/O/commit still preserves the
// artifact and poisons this handle; this is not a filesystem/SQLite distributed
// transaction and cannot promise rollback after power loss or external deletion.
func (s *Store) StageSyncBatch(ctx context.Context, day string, rows []Row, target TransferTarget, a batchmeta.Announcement, patch SyncPatch) (_ InlineRecord, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	admitted := false
	defer func() {
		// Cancellation of read-only admission checks is transient, not corrupt state.
		if !admitted && ctx.Err() != nil {
			err = ctx.Err()
		}
	}()
	var zero InlineRecord
	if e := ctx.Err(); e != nil {
		return zero, e
	}
	if s.closed || s.uncertain || s.active != nil || s.schema < 5 || !target.valid() || len(rows) > MaxRows {
		return zero, ErrState
	}
	if e := s.budget(ctx, MaxFileBytes+(1<<20)); e != nil {
		return zero, e
	}
	date, e := time.Parse(time.DateOnly, day)
	if e != nil || date.Format(time.DateOnly) != day || date.Year() < 2000 || date.Year() > 2100 {
		return zero, ErrState
	}
	for _, r := range rows {
		if !validRow(r) {
			return zero, ErrLimit
		}
	}
	if !patch.validHours() || patch.Finish && patch.Pass == nil || patch.Pass != nil && (!patch.Pass.Valid() || patch.Hour != nil) {
		return zero, ErrState
	}
	var count, pending int
	if s.db.QueryRowContext(ctx, "SELECT count(*),COALESCE(SUM(state='reading' AND abandonment=''),0) FROM lots").Scan(&count, &pending) != nil || count >= 128 || pending != 0 {
		return zero, ErrState
	}
	var pinned string
	canonical, _ := json.Marshal(target)
	if s.db.QueryRowContext(ctx, "SELECT target FROM transfer_identity WHERE singleton=1").Scan(&pinned) != nil || pinned != string(canonical) {
		return zero, ErrState
	}
	if e = ctx.Err(); e != nil {
		return zero, e
	}
	// All subsequent work is bounded local I/O. Keep context values, not the
	// preparedCycle deadline/service-stop signal. Network uses the original ctx.
	admitted = true
	local := context.WithoutCancel(ctx)
	raw := make([]byte, 16)
	if _, e = rand.Read(raw); e != nil {
		return zero, ErrState
	}
	id := hex.EncodeToString(raw)
	key, e := uuid.NewRandom()
	if e != nil {
		return zero, ErrState
	}
	path := filepath.Join(s.root, id+".parquet")
	f, e := s.newFile(path)
	if e != nil {
		return zero, privatefs.Diagnose("spool_criar_lote", ErrState, e)
	}
	// Remove only our exclusive new artifact, and only before an uncertain commit.
	closed, keep := false, false
	defer func() {
		if !closed && f.Close() != nil {
			s.uncertain = true
			keep = true
		}
		if !keep {
			if e := os.Remove(path); e != nil {
				s.uncertain = true
			}
		}
	}()
	if e = checkPrivate(path); e != nil {
		return zero, e
	}
	s.batchStep("begin")
	writer := parquet.NewGenericWriter[Row](&limiter{w: f}, parquet.Compression(&zstd.Codec{}), parquet.MaxRowsPerRowGroup(200), parquet.KeyValueMetadata("crmf.local.format", Format))
	for start := 0; start < len(rows); start += 200 {
		page := rows[start:min(start+200, len(rows))]
		n, we := writer.Write(page)
		if we != nil || n != len(page) || writer.Flush() != nil {
			return zero, ErrState
		}
		s.batchStep("append")
	}
	s.batchStep("seal")
	if writer.Close() != nil || f.Sync() != nil {
		return zero, ErrState
	}
	ce := f.Close()
	closed = true
	if ce != nil {
		s.uncertain = true
		keep = true
		return zero, ErrState
	}
	// Recheck under a hard read bound too, including on x86. Never trust an
	// externally changed artifact to retain the size enforced by our writer.
	read, e := os.Open(path)
	if e != nil {
		return zero, ErrState
	}
	body, e := io.ReadAll(io.LimitReader(read, (256<<10)+1))
	re := read.Close()
	if e != nil || re != nil || len(body) > 256<<10 || verify(body, int64(len(rows))) != nil {
		return zero, ErrLimit
	}
	sum := sha256.Sum256(body)
	a.SHA256, a.Size, a.RowCount = hex.EncodeToString(sum[:]), int64(len(body)), int64(len(rows))
	a.WindowFrom, a.WindowTo = day, day
	encoded, _ := json.Marshal(a)
	if a.Version != 2 || a.Track != "hot" {
		return zero, ErrState
	}
	if _, e = batchmeta.Decode(bytes.NewReader(encoded)); e != nil {
		return zero, ErrState
	}
	patchJSON, e := json.Marshal(patch)
	if e != nil {
		return zero, ErrState
	}
	s.batchStep("prepare")
	tx, e := s.db.BeginTx(local, nil)
	if e != nil {
		return zero, ErrState
	}
	committed := false
	defer func() {
		if !committed {
			if tx.Rollback() != nil {
				s.uncertain = true
				keep = true
			}
		}
	}()
	if _, e = tx.ExecContext(local, "INSERT INTO lots(id,day,state,rows,bytes,sha) VALUES(?,?,'ready',?,?,?)", id, day, len(rows), len(body), a.SHA256); e != nil {
		return zero, ErrState
	}
	if _, e = tx.ExecContext(local, "INSERT INTO transfers(local_id,request_id,state,announcement) VALUES(?,?,'prepared',?)", id, key.String(), string(encoded)); e != nil {
		return zero, ErrState
	}
	if _, e = tx.ExecContext(local, "INSERT INTO inline_transfers(local_id,max_attempts) VALUES(?,5)", id); e != nil {
		return zero, ErrState
	}
	if _, e = tx.ExecContext(local, "INSERT INTO sync_intents(local_id,patch) VALUES(?,?)", id, string(patchJSON)); e != nil {
		return zero, ErrState
	}
	s.batchStep("commit")
	// Once Commit starts its outcome may be uncertain; never unlink evidence.
	keep = true
	committed = true
	if tx.Commit() != nil {
		s.uncertain = true
		return zero, ErrState
	}
	s.batchStep("committed")
	return InlineRecord{TransferRecord: TransferRecord{Inline: true, LocalID: id, RequestID: key, State: "prepared", Target: target, Announcement: a}, MaxAttempts: 5, InlineState: "pending"}, nil
}
func (s *Store) batchStep(step string) {
	if s.syncBatchStep != nil {
		s.syncBatchStep(step)
	}
}
