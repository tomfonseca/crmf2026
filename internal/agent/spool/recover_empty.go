package spool

import (
	"context"

	"github.com/crmf/crmf/internal/agent/privatefs"
)

// Recovery is deliberately narrower than explicit abandonment: absence plus
// zero catalog rows/bytes/digest only. An existing zero-length artifact may have
// belonged to a source read; never infer safety from the catalog row count alone.
func (s *Store) recoverMissingEmpty(ctx context.Context) error {
	report, e := s.Inspect(ctx)
	if e != nil {
		return e
	}
	for _, lot := range report.Lots {
		if lot.State != "reading" || lot.Artifact.Present {
			continue
		}
		var rows, bytes int64
		var sha string
		if e = s.db.QueryRowContext(ctx, "SELECT rows,bytes,sha FROM lots WHERE id=?", lot.ID).Scan(&rows, &bytes, &sha); e != nil {
			return ErrState
		}
		if rows != 0 || bytes != 0 || sha != "" {
			return ErrState
		}
		if _, e = s.Abandon(ctx, lot.ID, lot.AbandonToken); e != nil {
			return e
		}
		privatefs.RecoveryEvent()
	}
	return nil
}
