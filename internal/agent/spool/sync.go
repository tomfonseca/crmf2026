package spool

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/rawsales"
)

type ConfirmedHour struct {
	Known bool
	Sum   rawsales.Checksum
}
type SyncState struct {
	Telemetry *agentcontrol.SyncTelemetry `json:",omitempty"`
	// ReadThrough deliberately ignores the old DataThrough sale-time checkpoint.
	ReadThrough string `json:",omitempty"`
	// DeltaInitialized distinguishes a genuinely empty source from legacy zero cursors.
	DeltaInitialized bool            `json:",omitempty"`
	ColdDays         map[string]bool `json:",omitempty"`
	PreviousReady    bool            `json:",omitempty"`
	Watermark        int64
	Day              string
	StartDay         string
	Hours            map[string][24]ConfirmedHour
	// Pass survives cycle/service boundaries. Its cursor advances only with a receipt.
	Pass *HourPass `json:",omitempty"`
	// Verify retains completed passes for a fresh checksum read next cycle,
	// including passes finishing after their original day has rolled over.
	Verify map[string][24]bool `json:",omitempty"`
}

// HourPass pins the checksum observed at the beginning of this pass, not the
// changing checksum seen by later cycles. Empty Time/ID means no confirmed rows.
type HourPass struct {
	Day       string
	Hour      int
	Reference rawsales.Checksum
	Time      string
	ID        int64
}

func (p HourPass) Valid() bool {
	d, e := time.Parse(time.DateOnly, p.Day)
	if e != nil || d.Format(time.DateOnly) != p.Day || d.Year() < 2000 || d.Year() > 2100 || p.Hour < 0 || p.Hour > 23 || p.Reference.Count < 0 || p.Reference.Count == 0 && (p.Reference.Sum != 0 || p.Reference.Xor != 0) {
		return false
	}
	if p.Time == "" {
		return p.ID == 0
	}
	stamp, e := time.Parse("2006-01-02 15:04:05", p.Time)
	return e == nil && stamp.Format("2006-01-02 15:04:05") == p.Time && stamp.Format(time.DateOnly) == p.Day && stamp.Hour() == p.Hour && p.ID > 0
}
func (p HourPass) samePass(q HourPass) bool {
	return p.Day == q.Day && p.Hour == q.Hour && p.Reference == q.Reference
}

// SyncPatch is attached before sending. Pass advances a durable hour cursor;
// Finish confirms its original reference only on the last processed batch.
// Day/Hour/Sum remain readable for pending batches produced before this fix.
type HourCheckpoint struct {
	Hour int
	Sum  rawsales.Checksum
}

type SyncPatch struct {
	// Hours confirms complete hours together with this lot's processed receipt.
	Hours  []HourCheckpoint `json:",omitempty"`
	Day    string
	Hour   *int
	Sum    rawsales.Checksum
	Pass   *HourPass `json:",omitempty"`
	Finish bool      `json:",omitempty"`
}

// EnableSync is an additive, opt-in v1..v4 -> v5 migration under the spool lease.
func (s *Store) EnableSync(ctx context.Context, target TransferTarget) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.uncertain || s.active != nil || !target.valid() || s.budget(ctx) != nil {
		return ErrState
	}
	if s.schema >= 5 {
		return nil
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return ErrState
	}
	defer tx.Rollback()
	s.uncertain = true
	run := func(q string) error { _, e := tx.ExecContext(ctx, q); return e }
	if s.schema == 1 {
		if migrateAbandonment(ctx, tx) != nil {
			return ErrState
		}
	}
	if s.schema < 3 {
		if run("CREATE TABLE transfer_identity(singleton INTEGER PRIMARY KEY CHECK(singleton=1),target TEXT NOT NULL)") != nil || run("CREATE TABLE transfers(local_id TEXT PRIMARY KEY REFERENCES lots(id),request_id TEXT NOT NULL UNIQUE,batch_id TEXT NOT NULL DEFAULT '',state TEXT NOT NULL CHECK(state IN ('prepared','reserve_attempted','reserved','upload_attempted','raw_received')),announcement TEXT NOT NULL)") != nil {
			return ErrState
		}
		b, _ := json.Marshal(target)
		if _, e = tx.ExecContext(ctx, "INSERT INTO transfer_identity VALUES(1,?)", string(b)); e != nil {
			return ErrState
		}
	} else {
		var pinned string
		b, _ := json.Marshal(target)
		if tx.QueryRowContext(ctx, "SELECT target FROM transfer_identity WHERE singleton=1").Scan(&pinned) != nil || pinned != string(b) {
			return ErrState
		}
	}
	if s.schema < 4 {
		if run("CREATE TABLE inline_transfers(local_id TEXT PRIMARY KEY REFERENCES transfers(local_id),attempts INTEGER NOT NULL DEFAULT 0,max_attempts INTEGER NOT NULL,state TEXT NOT NULL DEFAULT 'pending' CHECK(state IN ('pending','inspection','processed')),receipt TEXT NOT NULL DEFAULT '')") != nil {
			return ErrState
		}
	}
	if migrateSync(ctx, tx) != nil || tx.Commit() != nil {
		return ErrState
	}
	s.schema = 5
	s.uncertain = false
	return nil
}
func migrateSync(ctx context.Context, tx *sql.Tx) error {
	for _, q := range []string{
		"CREATE TABLE sync_state(singleton INTEGER PRIMARY KEY CHECK(singleton=1),state TEXT NOT NULL)",
		`INSERT INTO sync_state VALUES(1,'{"Watermark":0,"Day":"","StartDay":"","Hours":{}}')`,
		"CREATE TABLE sync_intents(local_id TEXT PRIMARY KEY REFERENCES inline_transfers(local_id),patch TEXT NOT NULL DEFAULT '{}',applied INTEGER NOT NULL DEFAULT 0,processed_at INTEGER)",
		"INSERT INTO sync_intents(local_id) SELECT local_id FROM inline_transfers",
		"CREATE TABLE sync_gc(local_id TEXT PRIMARY KEY)",
		"UPDATE identity SET version=5",
	} {
		if _, e := tx.ExecContext(ctx, q); e != nil {
			return ErrState
		}
	}
	return nil
}

func (s *Store) SyncState(ctx context.Context) (SyncState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.syncState(ctx)
}
func (s *Store) syncState(ctx context.Context) (SyncState, error) {
	state := SyncState{Hours: map[string][24]ConfirmedHour{}}
	if s.closed || s.uncertain {
		return state, ErrState
	}
	if s.schema < 5 {
		return state, nil
	}
	var data string
	if s.db.QueryRowContext(ctx, "SELECT state FROM sync_state WHERE singleton=1").Scan(&data) != nil || json.Unmarshal([]byte(data), &state) != nil || state.Watermark < 0 || state.Hours == nil {
		return SyncState{}, ErrState
	}
	if state.Pass != nil && !state.Pass.Valid() {
		return SyncState{}, ErrState
	}
	return state, nil
}

// SaveSyncObservation updates only day bookkeeping or a zero-row hour. Nonempty
// hours must be confirmed through ConfirmSync after a durable processed receipt.
func (s *Store) SaveSyncObservation(ctx context.Context, day string, emptyHour *int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.schema < 5 {
		return ErrState
	}
	st, e := s.syncState(ctx)
	if e != nil {
		return e
	}
	d, e := time.Parse(time.DateOnly, day)
	if e != nil {
		return ErrState
	}
	if emptyHour != nil {
		if *emptyHour < 0 || *emptyHour > 23 {
			return ErrState
		}
		h := st.Hours[day]
		h[*emptyHour] = ConfirmedHour{Known: true}
		st.Hours[day] = h
	} else {
		st.Day = day
		if st.StartDay == "" {
			st.StartDay = day
		}
		previous := d.AddDate(0, 0, -1).Format(time.DateOnly)
		for key := range st.Hours {
			if key != day && key != previous && st.Verify[key] == ([24]bool{}) {
				delete(st.Hours, key)
			}
		}
	}
	data, _ := json.Marshal(st)
	_, e = s.db.ExecContext(ctx, "UPDATE sync_state SET state=? WHERE singleton=1", string(data))
	return e
}

// SaveSyncCursor persists read-only progress even when no inline lot was needed.
// Initialization pins the source snapshot and bootstrap day in one atomic write.
// Hour receipts/checksums remain independent and are never synthesized here.
func (s *Store) SaveSyncCursor(ctx context.Context, day string, watermark int64, initialize bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.schema < 5 || watermark < 0 {
		return ErrState
	}
	st, e := s.syncState(ctx)
	if e != nil {
		return e
	}
	if initialize {
		if _, e = time.Parse(time.DateOnly, day); e != nil {
			return ErrState
		}
		if st.StartDay == "" {
			st.StartDay = day
			st.Day = day
		}
		st.DeltaInitialized = true
	}
	st.Watermark = max(st.Watermark, watermark)
	data, _ := json.Marshal(st)
	_, e = s.db.ExecContext(ctx, "UPDATE sync_state SET state=? WHERE singleton=1", string(data))
	return e
}
func (s *Store) StageSync(ctx context.Context, id string, patch SyncPatch) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.uncertain || s.schema < 5 {
		return ErrState
	}
	if patch.Finish && patch.Pass == nil || patch.Pass != nil && (!patch.Pass.Valid() || patch.Hour != nil) {
		return ErrState
	}
	if patch.Hour != nil {
		if _, e := time.Parse(time.DateOnly, patch.Day); e != nil || *patch.Hour < 0 || *patch.Hour > 23 {
			return ErrState
		}
	}
	if !patch.validHours() {
		return ErrState
	}
	b, e := json.Marshal(patch)
	if e != nil {
		return ErrState
	}
	result, e := s.db.ExecContext(ctx, "UPDATE sync_intents SET patch=? WHERE local_id=? AND applied=0 AND EXISTS(SELECT 1 FROM inline_transfers WHERE local_id=? AND state='pending' AND attempts=0)", string(b), id, id)
	if e != nil {
		return ErrState
	}
	n, e := result.RowsAffected()
	if e != nil || n != 1 {
		return ErrState
	}
	return nil
}

// ConfirmSync atomically merges the receipt watermark and optional final-hour
// checkpoint. Replaying this operation after process termination is harmless.
func (s *Store) ConfirmSync(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.schema < 5 {
		return ErrState
	}
	st, e := s.syncState(ctx)
	if e != nil {
		return e
	}
	records, e := s.inlineRecords(ctx)
	if e != nil {
		return e
	}
	var found *InlineRecord
	for i := range records {
		if records[i].LocalID == id {
			found = &records[i]
		}
	}
	if found == nil || found.InlineState != "processed" {
		return ErrState
	}
	var patchData string
	var applied int
	// Every inline row in v5 has an intent, even before the coordinator adds one.
	if s.db.QueryRowContext(ctx, "SELECT patch,applied FROM sync_intents WHERE local_id=?", id).Scan(&patchData, &applied) != nil {
		return ErrState
	}
	if applied == 1 {
		return nil
	}
	var patch SyncPatch
	if json.Unmarshal([]byte(patchData), &patch) != nil {
		return ErrState
	}
	if !patch.validHours() || len(patch.Hours) > 0 && (patch.Day != found.Announcement.WindowFrom || patch.Day != found.Announcement.WindowTo) {
		return ErrState
	}
	for _, checkpoint := range patch.Hours {
		h := st.Hours[patch.Day]
		h[checkpoint.Hour] = ConfirmedHour{true, checkpoint.Sum}
		st.Hours[patch.Day] = h
		markSyncVerification(&st, patch.Day, checkpoint.Hour)
	}
	st.Watermark = max(st.Watermark, found.Announcement.WatermarkTo)
	if patch.Pass != nil {
		next := *patch.Pass
		if !next.Valid() || st.Pass == nil || !st.Pass.samePass(next) || next.Day != found.Announcement.WindowFrom || next.ID <= found.Announcement.WatermarkFrom || next.ID > found.Announcement.WatermarkTo || next.Time < st.Pass.Time || (next.Time == st.Pass.Time && next.ID <= st.Pass.ID) {
			return ErrState
		}
		st.Pass = &next
		if patch.Finish {
			h := st.Hours[next.Day]
			h[next.Hour] = ConfirmedHour{true, next.Reference}
			st.Hours[next.Day] = h
			markSyncVerification(&st, next.Day, next.Hour)
			st.Pass = nil
		}
	} else if patch.Finish {
		return ErrState
	}
	if patch.Hour != nil {
		if *patch.Hour < 0 || *patch.Hour > 23 {
			return ErrState
		}
		h := st.Hours[patch.Day]
		h[*patch.Hour] = ConfirmedHour{true, patch.Sum}
		st.Hours[patch.Day] = h
		markSyncVerification(&st, patch.Day, *patch.Hour)
	}
	b, _ := json.Marshal(st)
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return ErrState
	}
	defer tx.Rollback()
	s.uncertain = true
	if _, e = tx.ExecContext(ctx, "UPDATE sync_state SET state=? WHERE singleton=1", string(b)); e != nil {
		return ErrState
	}
	if _, e = tx.ExecContext(ctx, "UPDATE sync_intents SET applied=1,processed_at=COALESCE(processed_at,unixepoch()) WHERE local_id=?", id); e != nil {
		return ErrState
	}
	if tx.Commit() != nil {
		return ErrState
	}
	s.uncertain = false
	return nil
}
