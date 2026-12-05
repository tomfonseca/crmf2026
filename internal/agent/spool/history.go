package spool

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/google/uuid"
)

type HistoryDay struct {
	Day, Generation, State string
	NextAttempt            int64
}
type HistoryPart struct {
	ID           uuid.UUID
	Announcement batchmeta.Announcement
	Body         []byte
	Attempts     int
	Received     bool
}

// EnableHistory is an additive v5 -> v6 migration on the independent cold spool.
func (s *Store) EnableHistory(ctx context.Context, target TransferTarget) error {
	if e := s.EnableSync(ctx, target); e != nil {
		return e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var pinned string
	canonical, _ := json.Marshal(target)
	if s.db.QueryRowContext(ctx, "SELECT target FROM transfer_identity WHERE singleton=1").Scan(&pinned) != nil || pinned != string(canonical) {
		return ErrState
	}
	if s.schema >= 6 {
		_, e := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS history_retries(day TEXT PRIMARY KEY, reason TEXT NOT NULL, agent_version TEXT NOT NULL, attempts INTEGER NOT NULL, next_attempt INTEGER NOT NULL, permanent INTEGER NOT NULL)`)
		return e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return ErrState
	}
	defer tx.Rollback()
	for _, q := range []string{
		`CREATE TABLE history_days(day TEXT PRIMARY KEY,generation TEXT NOT NULL,state TEXT NOT NULL CHECK(state IN ('reading','pending','sent','confirmed')))`,
		`CREATE TABLE history_parts(day TEXT NOT NULL,part INTEGER NOT NULL,request_id TEXT NOT NULL UNIQUE,announcement TEXT NOT NULL,body BLOB NOT NULL,attempts INTEGER NOT NULL DEFAULT 0,received INTEGER NOT NULL DEFAULT 0,PRIMARY KEY(day,part))`,
		`CREATE TABLE history_retries(day TEXT PRIMARY KEY, reason TEXT NOT NULL, agent_version TEXT NOT NULL, attempts INTEGER NOT NULL, next_attempt INTEGER NOT NULL, permanent INTEGER NOT NULL)`,
		`UPDATE identity SET version=6`,
	} {
		if _, e = tx.ExecContext(ctx, q); e != nil {
			return ErrState
		}
	}
	if tx.Commit() != nil {
		s.uncertain = true
		return ErrState
	}
	s.schema = 6
	return nil
}
func (s *Store) HistoryDays(ctx context.Context) ([]HistoryDay, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.uncertain || s.schema < 6 {
		return nil, ErrState
	}
	rows, e := s.db.QueryContext(ctx, "SELECT d.day,d.generation,CASE WHEN coalesce(r.permanent,0)=1 THEN 'failed' ELSE d.state END,coalesce(r.next_attempt,0) FROM history_days d LEFT JOIN history_retries r USING(day) ORDER BY d.day DESC")
	if e != nil {
		return nil, ErrState
	}
	defer rows.Close()
	var result []HistoryDay
	for rows.Next() {
		var d HistoryDay
		if rows.Scan(&d.Day, &d.Generation, &d.State, &d.NextAttempt) != nil {
			return nil, ErrState
		}
		date, de := time.Parse(time.DateOnly, d.Day)
		id, ie := uuid.Parse(d.Generation)
		if de != nil || date.Format(time.DateOnly) != d.Day || ie != nil || id.Version() != 7 || id.String() != d.Generation {
			return nil, ErrState
		}
		result = append(result, d)
	}
	return result, rows.Err()
}

// BeginHistory discards only an uncommitted read or explicitly rejected generation.
func (s *Store) BeginHistory(ctx context.Context, day string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.uncertain || s.schema < 6 {
		return "", ErrState
	}
	id, e := uuid.NewV7()
	if e != nil {
		return "", ErrState
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return "", ErrState
	}
	defer tx.Rollback()
	var state string
	e = tx.QueryRowContext(ctx, "SELECT state FROM history_days WHERE day=?", day).Scan(&state)
	if e != nil && e != sql.ErrNoRows || state != "" && state != "reading" {
		return "", ErrState
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM history_parts WHERE day=?", day); e != nil {
		return "", ErrState
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO history_days VALUES(?,?,'reading') ON CONFLICT(day) DO UPDATE SET generation=excluded.generation,state='reading'", day, id.String()); e != nil {
		return "", ErrState
	}
	if tx.Commit() != nil {
		s.uncertain = true
		return "", ErrState
	}
	return id.String(), nil
}
func (s *Store) AppendHistory(ctx context.Context, day string, part int, a batchmeta.Announcement, body []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.uncertain || s.schema < 6 || part < 1 || len(body) < 1 || len(body) > 256<<10 {
		return ErrState
	}
	var state, generation string
	if s.db.QueryRowContext(ctx, "SELECT state,generation FROM history_days WHERE day=?", day).Scan(&state, &generation) != nil || state != "reading" || generation != a.Generation {
		return ErrState
	}
	// Bound the independent queue to 256 MiB, including an unfinished day.
	var size int64
	if s.db.QueryRowContext(ctx, "SELECT COALESCE(SUM(length(body)),0) FROM history_parts").Scan(&size) != nil || size+int64(len(body)) > 256<<20 {
		return ErrLimit
	}
	data, _ := json.Marshal(a)
	_, e := s.db.ExecContext(ctx, "INSERT INTO history_parts(day,part,request_id,announcement,body) VALUES(?,?,?,?,?)", day, part, uuid.NewString(), string(data), body)
	if e != nil {
		return ErrState
	}
	return nil
}
func (s *Store) SealHistory(ctx context.Context, day string, parts int, sum batchmeta.DayChecksum) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.uncertain || parts < 1 {
		return ErrState
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return ErrState
	}
	defer tx.Rollback()
	rows, e := tx.QueryContext(ctx, "SELECT part,announcement FROM history_parts WHERE day=? ORDER BY part", day)
	if e != nil {
		return ErrState
	}
	var announcements []batchmeta.Announcement
	for rows.Next() {
		var n int
		var data string
		var a batchmeta.Announcement
		if rows.Scan(&n, &data) != nil || json.Unmarshal([]byte(data), &a) != nil || n != len(announcements)+1 {
			_ = rows.Close()
			return ErrState
		}
		announcements = append(announcements, a)
	}
	re := rows.Err()
	_ = rows.Close()
	if re != nil || len(announcements) != parts {
		return ErrState
	}
	for _, a := range announcements {
		a.Parts = parts
		a.DayRows = sum.Count
		a.DayChecksum = sum
		data, _ := json.Marshal(a)
		if _, e = batchmeta.Decode(bytes.NewReader(data)); e != nil {
			return ErrState
		}
		if _, e = tx.ExecContext(ctx, "UPDATE history_parts SET announcement=? WHERE day=? AND part=?", string(data), day, a.Part); e != nil {
			return ErrState
		}
	}
	if _, e = tx.ExecContext(ctx, "UPDATE history_days SET state='pending' WHERE day=? AND state='reading'", day); e != nil {
		return ErrState
	}
	if tx.Commit() != nil {
		s.uncertain = true
		return ErrState
	}
	return nil
}

// ReadHistoryPart retains at most one 256 KiB payload, including on x86.
func (s *Store) ReadHistoryPart(ctx context.Context, day string, part int) (HistoryPart, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var p HistoryPart
	if s.closed || s.uncertain || part < 1 {
		return p, ErrState
	}
	var id, data string
	if s.db.QueryRowContext(ctx, "SELECT request_id,announcement,body,attempts,received FROM history_parts WHERE day=? AND part=?", day, part).Scan(&id, &data, &p.Body, &p.Attempts, &p.Received) != nil {
		return p, ErrState
	}
	var e error
	p.ID, e = uuid.Parse(id)
	if e != nil || p.ID == uuid.Nil || p.ID.String() != id {
		return HistoryPart{}, ErrState
	}
	p.Announcement, e = batchmeta.Decode(strings.NewReader(data))
	if e != nil || p.Announcement.Version != 3 || p.Announcement.WindowFrom != day || p.Announcement.Part != part || p.Attempts < 0 || p.Received && p.Attempts == 0 {
		return HistoryPart{}, ErrState
	}
	sum := sha256.Sum256(p.Body)
	if hex.EncodeToString(sum[:]) != p.Announcement.SHA256 || int64(len(p.Body)) != p.Announcement.Size {
		return HistoryPart{}, ErrState
	}
	return p, nil
}
func (s *Store) AttemptHistory(ctx context.Context, day string, part int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.uncertain || s.schema < 6 {
		return ErrState
	}
	// Diagnostic counter only: saturate within x86 int range, never eligibility.
	// Existing v6 parts at the former limit (20) need no destructive migration.
	result, e := s.db.ExecContext(ctx, "UPDATE history_parts SET attempts=min(attempts+1,2147483647) WHERE day=? AND part=? AND received=0", day, part)
	if e != nil {
		return ErrState
	}
	n, e := result.RowsAffected()
	if e != nil || n != 1 {
		return ErrState
	}
	return nil
}
func (s *Store) ReceiveHistory(ctx context.Context, day string, part int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.uncertain {
		return ErrState
	}
	result, e := s.db.ExecContext(ctx, "UPDATE history_parts SET received=1 WHERE day=? AND part=? AND attempts>0", day, part)
	if e != nil {
		return ErrState
	}
	n, e := result.RowsAffected()
	if e != nil || n != 1 {
		return ErrState
	}
	return nil
}

// Only the coordinator with a checked receipt may confirm or reset a sent day.
func (s *Store) SetHistoryState(ctx context.Context, day, state string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if state != "sent" && state != "confirmed" && state != "reading" {
		return ErrState
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return ErrState
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "UPDATE history_days SET state=? WHERE day=?", state, day); e != nil {
		return ErrState
	}
	if state == "confirmed" || state == "reading" {
		if _, e = tx.ExecContext(ctx, "DELETE FROM history_parts WHERE day=?", day); e != nil {
			return ErrState
		}
	}
	if tx.Commit() != nil {
		s.uncertain = true
		return ErrState
	}
	return nil
}
