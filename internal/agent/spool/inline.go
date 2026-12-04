package spool

import (
	"context"
	"encoding/json"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
)

// InlineRecord preserves the E08 retry budget across restarts. A consumed
// attempt may have reached the server even when no response was received.
type InlineRecord struct {
	TransferRecord
	Attempts    int                    `json:"attempts"`
	MaxAttempts int                    `json:"max_attempts"`
	InlineState string                 `json:"inline_state"`
	Processing  rawprotocol.Processing `json:"processing"`
}

func (s *Store) PrepareInline(ctx context.Context, id string, target TransferTarget, a batchmeta.Announcement, maxAttempts int) (InlineRecord, error) {
	if maxAttempts == 0 {
		maxAttempts = 5
	}
	r, e := s.prepareTransfer(ctx, id, target, a.Track, a.ConnectorVersion, &a, maxAttempts)
	if e != nil {
		return InlineRecord{}, e
	}
	return InlineRecord{TransferRecord: r, MaxAttempts: maxAttempts, InlineState: "pending"}, nil
}

// PrepareSyncInline atomically binds the local checkpoints to the retryable
// request. Recovery must never send a repair lot whose patch was not committed.
func (s *Store) PrepareSyncInline(ctx context.Context, id string, target TransferTarget, a batchmeta.Announcement, patch SyncPatch) (InlineRecord, error) {
	r, err := s.prepareTransfer(ctx, id, target, a.Track, a.ConnectorVersion, &a, 5, patch)
	if err != nil {
		return InlineRecord{}, err
	}
	return InlineRecord{TransferRecord: r, MaxAttempts: 5, InlineState: "pending"}, nil
}
func (s *Store) inlineRecords(ctx context.Context) ([]InlineRecord, error) {
	if s.schema < 4 {
		return nil, nil
	}
	transfers, e := s.transferRecords(ctx)
	if e != nil {
		return nil, ErrState
	}
	var result []InlineRecord
	for _, t := range transfers {
		if !t.Inline {
			continue
		}
		r := InlineRecord{TransferRecord: t}
		var receipt string
		if s.db.QueryRowContext(ctx, "SELECT attempts,max_attempts,state,receipt FROM inline_transfers WHERE local_id=?", t.LocalID).Scan(&r.Attempts, &r.MaxAttempts, &r.InlineState, &receipt) != nil || r.MaxAttempts < 1 || r.MaxAttempts > 20 || r.Attempts < 0 || r.Attempts > r.MaxAttempts || t.State != "prepared" || t.Announcement.Version != 2 {
			return nil, ErrState
		}
		switch r.InlineState {
		case "pending", "inspection":
			if receipt != "" {
				return nil, ErrState
			}
		case "processed":
			p, e := rawprotocol.DecodeProcessing([]byte(receipt))
			if e != nil || !inlineMatches(r, p) || r.Attempts == 0 {
				return nil, ErrState
			}
			r.Processing = p
		default:
			return nil, ErrState
		}
		result = append(result, r)
	}
	var count int
	if s.db.QueryRowContext(ctx, "SELECT count(*) FROM inline_transfers").Scan(&count) != nil || count != len(result) {
		return nil, ErrState
	}
	return result, nil
}
func (s *Store) InlineTransfers(ctx context.Context) ([]InlineRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.uncertain || s.active != nil || s.budget(ctx) != nil {
		return nil, ErrState
	}
	return s.inlineRecords(ctx)
}
func inlineMatches(r InlineRecord, p rawprotocol.Processing) bool {
	return p.Processed && p.Receipt.Identity == r.Target.Identity && p.Receipt.RequestID == r.RequestID && p.Receipt.Announcement == r.Announcement
}

// UpdateInline is compare-and-swap under the exclusive spool lease. Increment
// BEFORE network I/O; never refund an uncertain attempt or replace its identity.
func (s *Store) UpdateInline(ctx context.Context, expected InlineRecord, next string, p rawprotocol.Processing) (InlineRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var zero InlineRecord
	if s.closed || s.uncertain || s.active != nil || s.budget(ctx) != nil {
		return zero, ErrState
	}
	records, e := s.inlineRecords(ctx)
	if e != nil {
		return zero, ErrState
	}
	found := false
	for _, r := range records {
		if r == expected {
			found = true
		}
	}
	if !found || expected.InlineState != "pending" {
		return zero, ErrState
	}
	attempts := expected.Attempts
	receipt := ""
	switch next {
	case "pending":
		if attempts >= expected.MaxAttempts {
			return zero, ErrState
		}
		attempts++
	case "inspection":
	case "processed":
		b, e := json.Marshal(p)
		if e != nil || attempts == 0 {
			return zero, ErrState
		}
		checked, e := rawprotocol.DecodeProcessing(b)
		if e != nil || !inlineMatches(expected, checked) {
			return zero, ErrState
		}
		receipt = string(b)
	default:
		return zero, ErrState
	}
	s.uncertain = true
	result, e := s.db.ExecContext(ctx, "UPDATE inline_transfers SET attempts=?,state=?,receipt=? WHERE local_id=? AND state='pending' AND attempts=?", attempts, next, receipt, expected.LocalID, expected.Attempts)
	if e != nil {
		return zero, ErrState
	}
	n, e := result.RowsAffected()
	if e != nil || n != 1 || ctx.Err() != nil {
		return zero, ErrState
	}
	s.uncertain = false
	expected.Attempts = attempts
	expected.InlineState = next
	expected.Processing = p
	return expected, nil
}
