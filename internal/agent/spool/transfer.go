package spool

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

// TransferTarget is pinned for the WHOLE spool on first explicit preparation.
// No token, password, private key or URL returned by a server is persisted here.
type TransferTarget struct {
	Origin string `json:"origin"`
	rawprotocol.Identity
}

func (t TransferTarget) valid() bool {
	u, e := url.Parse(t.Origin)
	return e == nil && t.Valid() && len(t.Origin) <= 300 && u.Scheme == "https" && u.Host != "" && u.Host == strings.ToLower(u.Host) && u.User == nil && u.Opaque == "" && u.Path == "" && u.RawPath == "" && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && u.RawFragment == "" && u.String() == t.Origin && !strings.ContainsAny(t.Origin, "\\%#?\r\n\t ")
}

type TransferRecord struct {
	Inline       bool                   `json:"inline,omitempty"`
	LocalID      string                 `json:"local_id"`
	RequestID    uuid.UUID              `json:"request_id"`
	BatchID      uuid.UUID              `json:"batch_id"`
	State        string                 `json:"state"`
	Target       TransferTarget         `json:"target"`
	Announcement batchmeta.Announcement `json:"announcement"`
}

func (s *Store) transferRecords(ctx context.Context) ([]TransferRecord, error) {
	if s.schema < 3 {
		return nil, nil
	}
	var targetData string
	if s.db.QueryRowContext(ctx, "SELECT target FROM transfer_identity WHERE singleton=1").Scan(&targetData) != nil {
		return nil, ErrState
	}
	var target TransferTarget
	if json.Unmarshal([]byte(targetData), &target) != nil || !target.valid() {
		return nil, ErrState
	}
	canonical, _ := json.Marshal(target)
	if string(canonical) != targetData {
		return nil, ErrState
	}
	var count int
	if s.db.QueryRowContext(ctx, "SELECT count(*) FROM transfer_identity").Scan(&count) != nil || count != 1 {
		return nil, ErrState
	}
	rows, e := s.db.QueryContext(ctx, "SELECT local_id,request_id,batch_id,state,announcement FROM transfers ORDER BY local_id LIMIT 129")
	if e != nil {
		return nil, ErrState
	}
	var records []TransferRecord
	var announcements []string
	for rows.Next() {
		var r TransferRecord
		var request, batch, announcement string
		if len(records) >= 128 || rows.Scan(&r.LocalID, &request, &batch, &r.State, &announcement) != nil {
			_ = rows.Close()
			return nil, ErrState
		}
		r.RequestID, e = uuid.Parse(request)
		if e != nil || r.RequestID == uuid.Nil || r.RequestID.String() != request {
			_ = rows.Close()
			return nil, ErrState
		}
		if batch != "" {
			r.BatchID, e = uuid.Parse(batch)
			if e != nil || r.BatchID == uuid.Nil || r.BatchID.String() != batch {
				_ = rows.Close()
				return nil, ErrState
			}
		}
		if r.State != "prepared" && r.State != "reserve_attempted" && r.State != "reserved" && r.State != "upload_attempted" && r.State != "raw_received" {
			_ = rows.Close()
			return nil, ErrState
		}
		needsBatch := r.State == "reserved" || r.State == "upload_attempted" || r.State == "raw_received"
		if needsBatch != (r.BatchID != uuid.Nil) {
			_ = rows.Close()
			return nil, ErrState
		}
		r.Target = target
		records = append(records, r)
		announcements = append(announcements, announcement)
	}
	e = rows.Err()
	ce := rows.Close()
	if e != nil || ce != nil {
		return nil, ErrState
	}
	for i := range records {
		r := &records[i]
		r.Announcement, e = batchmeta.Decode(strings.NewReader(announcements[i]))
		if e != nil {
			return nil, ErrState
		}
		canonical, _ := json.Marshal(r.Announcement)
		if string(canonical) != announcements[i] {
			return nil, ErrState
		}
		receipt, _, e := s.readReady(ctx, r.LocalID)
		if e != nil || receipt.SHA256 != r.Announcement.SHA256 || receipt.Bytes != r.Announcement.Size || receipt.Rows != r.Announcement.RowCount {
			return nil, ErrState
		}
		var day string
		if s.db.QueryRowContext(ctx, "SELECT day FROM lots WHERE id=? AND state='ready'", r.LocalID).Scan(&day) != nil || r.Announcement.WindowFrom != day || r.Announcement.WindowTo != day {
			return nil, ErrState
		}
	}
	if s.schema >= 4 {
		for i := range records {
			var n int
			if s.db.QueryRowContext(ctx, "SELECT count(*) FROM inline_transfers WHERE local_id=?", records[i].LocalID).Scan(&n) != nil {
				return nil, ErrState
			}
			records[i].Inline = n == 1
		}
	}
	return records, nil
}
func (s *Store) Transfers(ctx context.Context) ([]TransferRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.uncertain || s.active != nil || s.budget(ctx) != nil {
		return nil, ErrState
	}
	return s.transferRecords(ctx)
}

// PrepareTransfer is an explicit additive v1/v2 -> v3 mutation. A durable UUID
// is committed BEFORE any network call. Existing preparation is NOT replaced.
func (s *Store) PrepareTransfer(ctx context.Context, id string, target TransferTarget, track, connector string) (TransferRecord, error) {
	return s.prepareTransfer(ctx, id, target, track, connector, nil, 0)
}
func (s *Store) prepareTransfer(ctx context.Context, id string, target TransferTarget, track, connector string, inline *batchmeta.Announcement, maxAttempts int, patches ...SyncPatch) (TransferRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var zero TransferRecord
	if s.closed || s.uncertain || s.active != nil || !target.valid() || s.budget(ctx) != nil {
		return zero, ErrState
	}
	records, e := s.transferRecords(ctx)
	if e != nil {
		return zero, ErrState
	}
	patchJSON := "{}"
	if len(patches) > 1 {
		return zero, ErrState
	}
	if len(patches) == 1 {
		p := patches[0]
		if inline == nil || s.schema < 5 || !p.validHours() || p.Finish && p.Pass == nil || p.Pass != nil && (!p.Pass.Valid() || p.Hour != nil) {
			return zero, ErrState
		}
		b, err := json.Marshal(p)
		if err != nil {
			return zero, ErrState
		}
		patchJSON = string(b)
	}
	for _, r := range records {
		if r.LocalID == id || r.Target != target {
			return zero, ErrState
		}
	}
	if s.schema >= 3 {
		var pinned string
		b, _ := json.Marshal(target)
		if s.db.QueryRowContext(ctx, "SELECT target FROM transfer_identity WHERE singleton=1").Scan(&pinned) != nil || pinned != string(b) {
			return zero, ErrState
		}
	}
	receipt, _, e := s.readReady(ctx, id)
	if e != nil {
		return zero, ErrState
	}
	var day string
	if s.db.QueryRowContext(ctx, "SELECT day FROM lots WHERE id=? AND state='ready'", id).Scan(&day) != nil {
		return zero, ErrState
	}
	a := batchmeta.Announcement{Version: 1, Stream: "sales_items", Track: track, SHA256: receipt.SHA256, Size: receipt.Bytes, RowCount: receipt.Rows, WindowFrom: day, WindowTo: day, ConnectorVersion: connector}
	if inline != nil {
		a = *inline
		if a.Version != 2 || a.SHA256 != receipt.SHA256 || a.Size != receipt.Bytes || a.RowCount != receipt.Rows || a.WindowFrom != day || a.WindowTo != day || a.Size > 256<<10 || maxAttempts < 1 || maxAttempts > 20 {
			return zero, ErrState
		}
	}
	encoded, _ := json.Marshal(a)
	if _, e = batchmeta.Decode(bytes.NewReader(encoded)); e != nil {
		return zero, ErrState
	}
	key, e := uuid.NewRandom()
	if e != nil {
		return zero, ErrState
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return zero, ErrState
	}
	defer tx.Rollback()
	s.uncertain = true
	if s.schema == 1 {
		if migrateAbandonment(ctx, tx) != nil {
			return zero, ErrState
		}
	}
	if s.schema < 3 {
		for _, q := range []string{
			"CREATE TABLE transfer_identity(singleton INTEGER PRIMARY KEY CHECK(singleton=1),target TEXT NOT NULL)",
			"CREATE TABLE transfers(local_id TEXT PRIMARY KEY REFERENCES lots(id),request_id TEXT NOT NULL UNIQUE,batch_id TEXT NOT NULL DEFAULT '',state TEXT NOT NULL CHECK(state IN ('prepared','reserve_attempted','reserved','upload_attempted','raw_received')),announcement TEXT NOT NULL)",
			"UPDATE identity SET version=3 WHERE version=2",
		} {
			if _, e = tx.ExecContext(ctx, q); e != nil {
				return zero, ErrState
			}
		}
		b, _ := json.Marshal(target)
		if _, e = tx.ExecContext(ctx, "INSERT INTO transfer_identity VALUES(1,?)", string(b)); e != nil {
			return zero, ErrState
		}
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO transfers(local_id,request_id,state,announcement)VALUES(?,?,'prepared',?)", id, key.String(), string(encoded)); e != nil {
		return zero, ErrState
	}
	if inline != nil {
		if s.schema < 4 {
			if _, e = tx.ExecContext(ctx, "CREATE TABLE inline_transfers(local_id TEXT PRIMARY KEY REFERENCES transfers(local_id),attempts INTEGER NOT NULL DEFAULT 0,max_attempts INTEGER NOT NULL,state TEXT NOT NULL DEFAULT 'pending' CHECK(state IN ('pending','inspection','processed')),receipt TEXT NOT NULL DEFAULT ''); UPDATE identity SET version=4 WHERE version=3;"); e != nil {
				return zero, ErrState
			}
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO inline_transfers(local_id,max_attempts) VALUES(?,?)", id, maxAttempts); e != nil {
			return zero, ErrState
		}
	}
	if inline != nil && s.schema >= 5 {
		if _, e = tx.ExecContext(ctx, "INSERT INTO sync_intents(local_id,patch) VALUES(?,?)", id, patchJSON); e != nil {
			return zero, ErrState
		}
	}
	if tx.Commit() != nil {
		return zero, ErrState
	}
	if s.schema < 3 {
		s.schema = 3
	}
	if inline != nil && s.schema < 4 {
		s.schema = 4
	}
	if ctx.Err() != nil {
		return zero, ErrState
	}
	s.uncertain = false
	return TransferRecord{Inline: inline != nil, LocalID: id, RequestID: key, State: "prepared", Target: target, Announcement: a}, nil
}

// AdvanceTransfer records intent BEFORE POST/PUT. Only a checked positive remote
// receipt may be passed by the coordinator to confirm a transition. Never reset
// an attempt or change its original target/request/descriptor. This method does
// not authenticate evidence itself and grants NO local deletion permission.
func (s *Store) AdvanceTransfer(ctx context.Context, expected TransferRecord, next string, batch uuid.UUID) (TransferRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var zero TransferRecord
	if s.closed || s.uncertain || s.active != nil || s.schema < 3 || expected.Inline || s.budget(ctx) != nil {
		return zero, ErrState
	}
	records, e := s.transferRecords(ctx)
	if e != nil {
		return zero, ErrState
	}
	found := false
	for _, r := range records {
		if r == expected {
			found = true
			break
		}
	}
	if !found {
		return zero, ErrState
	}
	allowed := expected.State == "prepared" && next == "reserve_attempted" && batch == uuid.Nil || expected.State == "reserve_attempted" && next == "reserved" && batch != uuid.Nil || expected.State == "reserved" && next == "upload_attempted" && batch == expected.BatchID || expected.State == "upload_attempted" && next == "raw_received" && batch == expected.BatchID
	if !allowed {
		return zero, ErrState
	}
	value := ""
	if batch != uuid.Nil {
		value = batch.String()
	}
	s.uncertain = true
	result, e := s.db.ExecContext(ctx, "UPDATE transfers SET state=?,batch_id=? WHERE local_id=? AND state=? AND request_id=?", next, value, expected.LocalID, expected.State, expected.RequestID.String())
	if e != nil {
		return zero, ErrState
	}
	n, e := result.RowsAffected()
	if e != nil || n != 1 || ctx.Err() != nil {
		return zero, ErrState
	}
	s.uncertain = false
	expected.State = next
	expected.BatchID = batch
	return expected, nil
}
