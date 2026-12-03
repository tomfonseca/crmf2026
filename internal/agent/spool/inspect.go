package spool

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"time"
)

// ArtifactObservation describes bytes, not source completeness. Missing is not
// an empty file; no physical row count is inferred for incomplete artifacts.
type ArtifactObservation struct {
	Present bool   `json:"present"`
	Bytes   *int64 `json:"size_bytes,omitempty"`
	SHA256  string `json:"sha256,omitempty"`
}
type LotInspection struct {
	ID            string              `json:"local_id"`
	Sequence      int64               `json:"local_sequence"`
	Day           string              `json:"day"`
	State         string              `json:"state"`
	Artifact      ArtifactObservation `json:"artifact"`
	Receipt       *Receipt            `json:"ready_receipt,omitempty"`
	AbandonToken  string              `json:"abandon_inspection_sha256,omitempty"`
	AbandonedFrom string              `json:"abandoned_inspection_sha256,omitempty"`
}
type Inspection struct {
	Format      string           `json:"local_format"`
	LocalOnly   bool             `json:"local_only"`
	SourceStore int32            `json:"source_store"`
	Lots        []LotInspection  `json:"lots"`
	Transfers   []TransferRecord `json:"transfers,omitempty"`
	Inline      []InlineRecord   `json:"inline,omitempty"`
}
type Abandonment struct {
	ID                  string `json:"local_id"`
	Sequence            int64  `json:"local_sequence"`
	State               string `json:"state"`
	PreservedInspection string `json:"preserved_inspection_sha256"`
	LocalOnly           bool   `json:"local_only"`
}

func validDigest(s string) bool {
	b, e := hex.DecodeString(s)
	return e == nil && len(b) == 32 && hex.EncodeToString(b) == s
}
func validID(s string) bool {
	b, e := hex.DecodeString(s)
	return e == nil && len(b) == 16 && hex.EncodeToString(b) == s
}
func (s *Store) catalogSQL() string {
	field := "''"
	if s.schema >= 2 {
		field = "abandonment"
	}
	return "SELECT id,seq,day,state,rows,bytes,sha," + field + " FROM lots ORDER BY seq LIMIT 129"
}
func (s *Store) observe(id string) (ArtifactObservation, error) {
	var zero ArtifactObservation
	if !validID(id) {
		return zero, ErrState
	}
	path := filepath.Join(s.root, id+".parquet")
	st, e := os.Lstat(path)
	if os.IsNotExist(e) {
		return zero, nil
	}
	if e != nil || !st.Mode().IsRegular() || st.Size() > MaxFileBytes || checkPrivate(path) != nil {
		return zero, ErrState
	}
	f, e := os.Open(path)
	if e != nil {
		return zero, ErrState
	}
	h := sha256.New()
	n, e := io.Copy(h, io.LimitReader(f, MaxFileBytes+1))
	ce := f.Close()
	if e != nil || ce != nil || n != st.Size() || n > MaxFileBytes {
		return zero, ErrState
	}
	return ArtifactObservation{Present: true, Bytes: &n, SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}
func observationDigest(store int32, id string, seq int64, day string, obs ArtifactObservation) string {
	// Fixed-order typed JSON under a domain. No path/clock/secret, no row values,
	// no production epoch. A copied/rolled-back whole spool is not fenced by this.
	descriptor := struct {
		Format   string
		Store    int32
		ID       string
		Sequence int64
		Day      string
		Artifact ArtifactObservation
	}{Format, store, id, seq, day, obs}
	b, _ := json.Marshal(descriptor)
	sum := sha256.Sum256(append([]byte("CRMF/local-capture-abandon/v1\x00"), b...))
	return hex.EncodeToString(sum[:])
}

// Inspect does not migrate or change application state. SQLite may perform its
// own normal journal recovery when opening. Requires the exclusive spool lease
// and no in-process active writer. Output contains metadata ONLY.
func (s *Store) Inspect(ctx context.Context) (Inspection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.inspect(ctx)
}
func (s *Store) inspect(ctx context.Context) (Inspection, error) {
	var zero Inspection
	if s.closed || s.uncertain || s.active != nil || ctx.Err() != nil || s.budget(ctx) != nil {
		return zero, ErrState
	}
	rows, e := s.db.QueryContext(ctx, s.catalogSQL())
	if e != nil {
		return zero, ErrState
	}
	type record struct {
		info             LotInspection
		rows, bytes      int64
		sha, abandonment string
	}
	records := []record{}
	for rows.Next() {
		var r record
		if len(records) >= 128 || rows.Scan(&r.info.ID, &r.info.Sequence, &r.info.Day, &r.info.State, &r.rows, &r.bytes, &r.sha, &r.abandonment) != nil {
			_ = rows.Close()
			return zero, ErrState
		}
		records = append(records, r)
	}
	e = rows.Err()
	ce := rows.Close()
	if e != nil || ce != nil {
		return zero, ErrState
	}
	report := Inspection{Format: Format, LocalOnly: true, SourceStore: s.store, Lots: make([]LotInspection, 0, len(records))}
	for _, r := range records {
		info := r.info
		day, e := time.Parse("2006-01-02", info.Day)
		if !validID(info.ID) || info.Sequence < 1 || e != nil || len(info.Day) != 10 || day.Year() < 2000 || day.Year() > 2100 {
			return zero, ErrState
		}
		info.Artifact, e = s.observe(info.ID)
		if e != nil {
			return zero, ErrState
		}
		switch info.State {
		case "ready":
			receipt, _, err := s.readReady(ctx, info.ID)
			if err != nil || info.Artifact.Bytes == nil || *info.Artifact.Bytes != receipt.Bytes || info.Artifact.SHA256 != receipt.SHA256 {
				return zero, ErrState
			}
			info.Receipt = &receipt
		case "reading":
			token := observationDigest(s.store, info.ID, info.Sequence, info.Day, info.Artifact)
			if r.abandonment != "" {
				if r.abandonment != token {
					return zero, ErrState
				}
				info.State = "abandoned"
				info.AbandonedFrom = token
			} else {
				info.AbandonToken = token
			}
		default:
			return zero, ErrState
		}
		report.Lots = append(report.Lots, info)
	}
	report.Transfers, e = s.transferRecords(ctx)
	if e != nil || ctx.Err() != nil {
		return zero, ErrState
	}
	report.Inline, e = s.inlineRecords(ctx)
	if e != nil {
		return zero, ErrState
	}
	return report, nil
}

// Abandon explicitly retires ONLY an inspected incomplete capture. It retains
// every byte and row, never seals/resumes/deletes, and never reuses a sequence.
// A stale token, ready/abandoned identity or active writer is an error. Commit
// uncertainty poisons this handle: close/reopen and inspect, do not retry.
func (s *Store) Abandon(ctx context.Context, id, expectedInspection string) (Abandonment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var zero Abandonment
	if !validID(id) || !validDigest(expectedInspection) {
		return zero, ErrState
	}
	report, e := s.inspect(ctx)
	if e != nil {
		return zero, ErrState
	}
	var target *LotInspection
	for i := range report.Lots {
		if report.Lots[i].ID == id {
			target = &report.Lots[i]
			break
		}
	}
	if target == nil || target.State != "reading" || target.AbandonToken != expectedInspection {
		return zero, ErrState
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return zero, ErrState
	}
	defer tx.Rollback()
	s.uncertain = true // remains true on ANY unconfirmed write/DDL/commit result.
	if s.schema == 1 {
		if migrateAbandonment(ctx, tx) != nil {
			return zero, ErrState
		}
	}
	result, e := tx.ExecContext(ctx, "UPDATE lots SET abandonment=? WHERE id=? AND state='reading' AND abandonment=''", expectedInspection, id)
	if e != nil {
		return zero, ErrState
	}
	n, e := result.RowsAffected()
	if e != nil || n != 1 {
		return zero, ErrState
	}
	if tx.Commit() != nil {
		return zero, ErrState
	}
	if s.schema < 2 {
		s.schema = 2
	}
	if ctx.Err() != nil {
		return zero, ErrState
	}
	s.uncertain = false
	return Abandonment{ID: id, Sequence: target.Sequence, State: "abandoned", PreservedInspection: expectedInspection, LocalOnly: true}, nil
}
func migrateAbandonment(ctx context.Context, tx *sql.Tx) error {
	// Additive schema v1 -> v2, including audit marker and uniqueness predicate,
	// in the SAME transaction as explicit abandonment. No table/counter rebuild.
	for _, q := range []string{
		"ALTER TABLE lots ADD COLUMN abandonment TEXT NOT NULL DEFAULT ''",
		"DROP INDEX one_read",
		"CREATE UNIQUE INDEX one_read ON lots(state) WHERE state='reading' AND abandonment=''",
		"UPDATE identity SET version=2 WHERE version=1",
	} {
		if _, e := tx.ExecContext(ctx, q); e != nil {
			return ErrState
		}
	}
	return nil
}
