package spool

import (
	"context"
	"time"
)

// DeferHistory retains the immutable generation/parts, but removes it from the
// runnable head. Permanent failures are NOT coverage. Attempts survive restart.
func (s *Store) DeferHistory(ctx context.Context, day, reason, version string, permanent bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.uncertain || s.schema < 6 {
		return ErrState
	}
	next := time.Now().UTC().Add(30 * time.Second).Unix()
	_, e := s.db.ExecContext(ctx, `INSERT INTO history_retries(day,reason,agent_version,attempts,next_attempt,permanent) VALUES(?,?,?,1,?,?) ON CONFLICT(day) DO UPDATE SET reason=excluded.reason,agent_version=excluded.agent_version,attempts=min(attempts+1,20),next_attempt=?+min(3600,30*(1<<min(attempts,7))),permanent=excluded.permanent`, day, reason, version, next, permanent, time.Now().UTC().Unix())
	return e
}

// RetryHistoryVersion reopens only explicitly rejected generations after an
// agent upgrade. Transient failures reuse their original generation and keys.
func (s *Store) RetryHistoryVersion(ctx context.Context, version string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.uncertain || s.schema < 6 {
		return ErrState
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return ErrState
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, `UPDATE history_days SET state='reading' WHERE day IN (SELECT day FROM history_retries WHERE permanent=1 AND agent_version<>?)`, version); e != nil {
		return ErrState
	}
	if _, e = tx.ExecContext(ctx, `DELETE FROM history_parts WHERE day IN (SELECT day FROM history_retries WHERE permanent=1 AND agent_version<>?)`, version); e != nil {
		return ErrState
	}
	if _, e = tx.ExecContext(ctx, `DELETE FROM history_retries WHERE permanent=1 AND agent_version<>?`, version); e != nil {
		return ErrState
	}
	if tx.Commit() != nil {
		s.uncertain = true
		return ErrState
	}
	return nil
}

func (s *Store) ClearHistoryRetry(ctx context.Context, day string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.uncertain {
		return ErrState
	}
	_, e := s.db.ExecContext(ctx, `DELETE FROM history_retries WHERE day=?`, day)
	return e
}
