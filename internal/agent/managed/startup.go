package managed

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"regexp"

	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/agent/source"
	"github.com/google/uuid"
)

func startupVersion(s string) bool {
	return regexp.MustCompile(`^(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})$`).MatchString(s)
}

// ProbeStartup is opt-in for an update trial. It performs bounded metadata-only
// RO diagnostics (including confirmed rollback) before publishing local health.
// This is NOT a server heartbeat or authorization to capture/load/delete data.
func (s *Store) ProbeStartup(ctx context.Context, trial uuid.UUID, version string) error {
	return s.probeStartup(ctx, trial, version, source.Diagnose)
}
func (s *Store) probeStartup(ctx context.Context, trial uuid.UUID, version string, diagnose func(context.Context, source.Config, []byte) (source.Report, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, e := s.status(ctx)
	if e != nil || state.Phase != "paired" || trial == uuid.Nil || !startupVersion(version) {
		return ErrState
	}
	key, pw, e := s.secrets()
	clear(key)
	if e != nil {
		return ErrState
	}
	defer clear(pw)
	if _, e = diagnose(ctx, s.config.Source, pw); e != nil {
		return ErrState
	}
	pid := uint32(os.Getpid())
	stamp, e := ProcessStamp(pid)
	if e != nil {
		return ErrState
	}
	s.uncertain = true
	_, e = s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS startup_health(singleton INTEGER PRIMARY KEY CHECK(singleton=1),installation TEXT NOT NULL,trial TEXT NOT NULL,version TEXT NOT NULL,pid INTEGER NOT NULL,process_stamp TEXT NOT NULL);`)
	if e != nil {
		return ErrState
	}
	_, e = s.db.ExecContext(ctx, `INSERT INTO startup_health VALUES(1,?,?,?,?,?) ON CONFLICT(singleton) DO UPDATE SET installation=excluded.installation,trial=excluded.trial,version=excluded.version,pid=excluded.pid,process_stamp=excluded.process_stamp`, s.config.InstallationID.String(), trial.String(), version, pid, stamp)
	if e != nil || ctx.Err() != nil {
		return ErrState
	}
	s.uncertain = false
	return nil
}

// StartupObserved opens ONLY the existing state.db in read-only mode, without
// taking the running agent's installation lease or opening/decrypting secrets.
// A fresh trial, exact version/installation and native process creation identity
// must ALL match. Callers must additionally verify the live SCM selection/PID.
func StartupObserved(ctx context.Context, root string, installation, trial uuid.UUID, version string, pid uint32, stamp string) (ok bool, err error) {
	if installation == uuid.Nil || trial == uuid.Nil || !startupVersion(version) || pid == 0 || stamp == "" || !filepath.IsAbs(root) || privatefs.Check(root) != nil {
		return false, ErrState
	}
	db, e := readOnlyState(root)
	if e != nil {
		return false, ErrState
	}
	db.SetMaxOpenConns(1)
	defer func() {
		if db.Close() != nil {
			ok = false
			err = ErrState
		}
	}()
	if _, e = db.ExecContext(ctx, `PRAGMA busy_timeout=1000;`); e != nil {
		return false, ErrState
	}
	var count int
	if db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type='table' AND name='startup_health'`).Scan(&count) != nil {
		return false, ErrState
	}
	if count == 0 {
		return false, nil
	}
	var i, t, v, st string
	var p uint32
	e = db.QueryRowContext(ctx, `SELECT installation,trial,version,pid,process_stamp FROM startup_health WHERE singleton=1`).Scan(&i, &t, &v, &p, &st)
	if e == sql.ErrNoRows {
		return false, nil
	}
	if e != nil {
		return false, ErrState
	}
	return i == installation.String() && t == trial.String() && v == version && p == pid && st == stamp, nil
}
