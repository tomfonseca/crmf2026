package spool

import (
	"context"
	"os"
	"path/filepath"
	"time"
)

// PruneSync removes only checkpoint-applied inline processed lots older than
// 24h. A durable deletion journal makes every filesystem/SQLite crash boundary
// recoverable, without treating other missing artifacts as successful deletion.
func (s *Store) PruneSync(ctx context.Context, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.uncertain || s.active != nil {
		return ErrState
	}
	if s.schema < 5 {
		return nil
	}
	_, e := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO sync_gc(local_id)
 SELECT i.local_id FROM sync_intents i JOIN inline_transfers t ON t.local_id=i.local_id
 WHERE i.applied=1 AND t.state='processed' AND i.processed_at<=?`, now.Add(-24*time.Hour).Unix())
	if e != nil {
		return ErrState
	}
	return s.recoverSyncGC(ctx)
}
func (s *Store) recoverSyncGC(ctx context.Context) error {
	if s.schema < 5 {
		return nil
	}
	rows, e := s.db.QueryContext(ctx, "SELECT local_id FROM sync_gc")
	if e != nil {
		return ErrState
	}
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) != nil || !validID(id) {
			_ = rows.Close()
			return ErrState
		}
		ids = append(ids, id)
	}
	if rows.Err() != nil || rows.Close() != nil {
		return ErrState
	}
	for _, id := range ids {
		var lots, eligible, transfers int
		if s.db.QueryRowContext(ctx, `SELECT
   (SELECT count(*) FROM lots WHERE id=?),
   (SELECT count(*) FROM inline_transfers t JOIN sync_intents i ON i.local_id=t.local_id WHERE t.local_id=? AND t.state='processed' AND i.applied=1),
   (SELECT count(*) FROM transfers WHERE local_id=?)`, id, id, id).Scan(&lots, &eligible, &transfers) != nil {
			return ErrState
		}
		// Either the original eligible record still exists, or the entire previous
		// catalogue transaction committed. Never let a journal retire live work.
		if (lots != 1 || eligible != 1 || transfers != 1) && (lots != 0 || eligible != 0 || transfers != 0) {
			return ErrState
		}
		// References are deleted in one SQLite transaction, but the journal stays
		// until the private artifact is gone. Opening can safely finish this intent.
		tx, e := s.db.BeginTx(ctx, nil)
		if e != nil {
			return ErrState
		}
		for _, q := range []string{"DELETE FROM sync_intents WHERE local_id=?", "DELETE FROM inline_transfers WHERE local_id=?", "DELETE FROM transfers WHERE local_id=?", "DELETE FROM lots WHERE id=?"} {
			if _, e = tx.ExecContext(ctx, q, id); e != nil {
				_ = tx.Rollback()
				return ErrState
			}
		}
		if tx.Commit() != nil {
			return ErrState
		}
		path := filepath.Join(s.root, id+".parquet")
		if _, e = os.Lstat(path); e == nil {
			if checkPrivate(path) != nil || os.Remove(path) != nil {
				return ErrState
			}
		} else if !os.IsNotExist(e) {
			return ErrState
		}
		if _, e = s.db.ExecContext(ctx, "DELETE FROM sync_gc WHERE local_id=?", id); e != nil {
			return ErrState
		}
	}
	return nil
}
