package spool

import (
	"context"
	"time"
)

// MarkPreviousReady records completion of the initial D-1 bootstrap. Each
// rollover still reconciles its new D-1 independently of this installation bit.
func (s *Store) MarkPreviousReady(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, e := s.syncState(ctx)
	if e != nil {
		return e
	}
	st.PreviousReady = true
	return s.writeSyncState(ctx, st)
}

// InitialHotReady proves the hot-owned portion of this month's first load.
// Live deltas/checks never revoke this first-coverage evidence.
func (s *Store) InitialHotReady(ctx context.Context, today string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, e := s.syncState(ctx)
	if e != nil {
		return false, e
	}
	d, e := time.Parse(time.DateOnly, today)
	if e != nil {
		return false, ErrState
	}
	for _, day := range []string{today, d.AddDate(0, 0, -1).Format(time.DateOnly)} {
		if day[:7] != today[:7] {
			continue
		}
		for _, h := range st.Hours[day] {
			if !h.Known {
				return false, nil
			}
		}
	}
	return true, nil
}
