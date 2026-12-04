package spool

import (
	"context"
	"time"
)

// HandOffCold is called while holding the shared ERP gate, immediately before
// the snapshot. False means ordinary hot work remains, not storage failure.
func (s *Store) HandOffCold(ctx context.Context, day, erpDay string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, e := time.Parse(time.DateOnly, day)
	today, te := time.Parse(time.DateOnly, erpDay)
	if e != nil || te != nil || d.Format(time.DateOnly) != day || today.Format(time.DateOnly) != erpDay || d.After(today.AddDate(0, 0, -2)) {
		return false, ErrState
	}
	st, e := s.syncState(ctx)
	if e != nil || s.schema < 5 {
		return false, ErrState
	}
	if st.Pass != nil && st.Pass.Day == day || st.Verify[day] != ([24]bool{}) {
		return false, nil
	}
	records, e := s.inlineRecords(ctx)
	if e != nil {
		return false, e
	}
	for _, r := range records {
		if r.Announcement.Track == "hot" && r.Announcement.WindowFrom <= day && r.Announcement.WindowTo >= day && r.InlineState != "processed" {
			return false, nil
		}
	}
	// A crash between sealing and announcement leaves a lot without a receipt.
	var unknown int
	if s.db.QueryRowContext(ctx, `SELECT count(*) FROM lots l WHERE day=? AND state!='abandoned' AND NOT EXISTS (SELECT 1 FROM transfers t WHERE t.local_id=l.id)`, day).Scan(&unknown) != nil {
		return false, ErrState
	}
	if unknown > 0 {
		return false, nil
	}
	// Legacy hot reservations also cannot be bypassed.
	transfers, e := s.transferRecords(ctx)
	if e != nil {
		return false, e
	}
	for _, r := range transfers {
		if !r.Inline && r.Announcement.Track == "hot" && r.Announcement.WindowFrom <= day && r.Announcement.WindowTo >= day && r.State != "raw_received" {
			return false, nil
		}
	}
	if st.ColdDays[day] {
		return true, nil
	}
	if st.ColdDays == nil {
		st.ColdDays = map[string]bool{}
	}
	st.ColdDays[day] = true
	return true, s.writeSyncState(ctx, st)
}
