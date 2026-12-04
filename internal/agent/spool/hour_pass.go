package spool

import (
	"context"
	"encoding/json"

	"github.com/crmf/crmf/internal/shared/rawsales"
)

func (s *Store) writeSyncState(ctx context.Context, state SyncState) error {
	b, e := json.Marshal(state)
	if e != nil {
		return ErrState
	}
	s.uncertain = true
	result, e := s.db.ExecContext(ctx, "UPDATE sync_state SET state=? WHERE singleton=1", string(b))
	if e != nil {
		return ErrState
	}
	n, e := result.RowsAffected()
	if e != nil || n != 1 {
		return ErrState
	}
	s.uncertain = false
	return nil
}

func markSyncVerification(st *SyncState, day string, hour int) {
	if st.Verify == nil {
		st.Verify = map[string][24]bool{}
	}
	hours := st.Verify[day]
	hours[hour] = true
	st.Verify[day] = hours
}

// AcknowledgeSyncHour clears only a reference matched by a fresh checksum read.
// New completions in the current cycle must wait for the next cycle's snapshot.
func (s *Store) AcknowledgeSyncHour(ctx context.Context, day string, hour int, sum rawsales.Checksum) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, e := s.syncState(ctx)
	if e != nil || hour < 0 || hour > 23 || st.ColdDays[day] {
		return ErrState
	}
	flags := st.Verify[day]
	if !flags[hour] || !st.Hours[day][hour].Known || st.Hours[day][hour].Sum != sum {
		return nil
	}
	flags[hour] = false
	if flags == ([24]bool{}) {
		delete(st.Verify, day)
	} else {
		st.Verify[day] = flags
	}
	return s.writeSyncState(ctx, st)
}

// BeginSyncHour persists the reference BEFORE reading/sending its first page.
// Calling it again for an active hour never replaces that reference or cursor.
func (s *Store) BeginSyncHour(ctx context.Context, pass HourPass) (HourPass, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, e := s.syncState(ctx)
	if e != nil || s.schema < 5 || !pass.Valid() || pass.Time != "" || pass.ID != 0 || st.ColdDays[pass.Day] {
		return HourPass{}, ErrState
	}
	if st.Pass != nil {
		if st.Pass.Day != pass.Day || st.Pass.Hour != pass.Hour {
			return HourPass{}, ErrState
		}
		return *st.Pass, nil
	}
	st.Pass = &pass
	if e = s.writeSyncState(ctx, st); e != nil {
		return HourPass{}, e
	}
	return pass, nil
}

// FinishEmptySyncHour handles EOF with no new lot. A nonempty cursor already
// proves the last batch was processed. With no receipt and a nonempty initial
// reference, drop only the pass (source changed before its first row); retry
// under a fresh reference next cycle, never assert unsent coverage.
func (s *Store) FinishEmptySyncHour(ctx context.Context, expected HourPass) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, e := s.syncState(ctx)
	if e != nil || st.Pass == nil || *st.Pass != expected {
		return ErrState
	}
	if expected.ID > 0 || expected.Reference.Count == 0 {
		h := st.Hours[expected.Day]
		h[expected.Hour] = ConfirmedHour{true, expected.Reference}
		st.Hours[expected.Day] = h
		if expected.ID > 0 {
			markSyncVerification(&st, expected.Day, expected.Hour)
		}
	}
	st.Pass = nil
	return s.writeSyncState(ctx, st)
}
