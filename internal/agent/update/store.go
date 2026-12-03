package update

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

type Store struct {
	mu          sync.Mutex
	root        string
	info        os.FileInfo
	db          *sql.DB
	lease       *os.File
	bad, closed bool
}

var quarantine sync.Map

// Create requires a NEW updater-only directory, never the agent state/spool.
// Baseline/binding are trusted installation assertions, NOT release admission.
// Controller.Check must positively verify them before any service mutation.
func Create(ctx context.Context, root, binding string, baseline Image) (*Store, error) {
	if !filepath.IsAbs(root) || !digest(binding) || !baseline.valid() || privatefs.CreateSystem(root) != nil {
		return nil, ErrUncertain
	}
	f, e := privatefs.NewSystemFile(filepath.Join(root, "lease.lock"))
	if e != nil {
		return nil, ErrUncertain
	}
	if _, e = f.WriteString("CRMF/updater-journal/v1\n"); e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil || ce != nil {
		return nil, ErrUncertain
	}
	f, e = privatefs.NewSystemFile(filepath.Join(root, "updates.db"))
	if e != nil {
		return nil, ErrUncertain
	}
	if f.Close() != nil {
		return nil, ErrUncertain
	}
	s, e := connect(ctx, root)
	if e != nil {
		return nil, e
	}
	raw, _ := json.Marshal(baseline)
	_, e = s.db.ExecContext(ctx, `CREATE TABLE settings(id INTEGER PRIMARY KEY CHECK(id=1),schema_version INTEGER NOT NULL CHECK(schema_version=1),binding TEXT NOT NULL,active BLOB NOT NULL,high_water TEXT NOT NULL);CREATE TABLE plans(id TEXT PRIMARY KEY, version TEXT NOT NULL UNIQUE, body BLOB NOT NULL,stage TEXT NOT NULL);CREATE TABLE events(seq INTEGER PRIMARY KEY AUTOINCREMENT,plan TEXT NOT NULL,stage TEXT NOT NULL);`)
	if e == nil {
		_, e = s.db.ExecContext(ctx, `INSERT INTO settings VALUES(1,1,?,?,?)`, binding, raw, baseline.Version)
	}
	if e != nil {
		s.bad = true
		_ = s.Close()
		return nil, ErrUncertain
	}
	return s, nil
}
func connect(ctx context.Context, root string) (*Store, error) {
	if !filepath.IsAbs(root) || privatefs.CheckSystem(root) != nil {
		return nil, ErrUncertain
	}
	entries, e := os.ReadDir(root)
	if e != nil {
		return nil, ErrUncertain
	}
	for _, entry := range entries {
		if entry.Name() != "lease.lock" && entry.Name() != "updates.db" && entry.Name() != "updates.db-journal" {
			return nil, ErrUncertain
		}
		if privatefs.CheckSystem(filepath.Join(root, entry.Name())) != nil {
			return nil, ErrUncertain
		}
	}
	lock := filepath.Join(root, "lease.lock")
	info, err := os.Stat(lock)
	if err != nil || info.Size() != int64(len("CRMF/updater-journal/v1\n")) {
		return nil, ErrUncertain
	}
	b, e := os.ReadFile(lock)
	if e != nil || string(b) != "CRMF/updater-journal/v1\n" {
		return nil, ErrUncertain
	}
	lease, e := os.OpenFile(lock, os.O_RDWR, 0)
	if e != nil {
		return nil, ErrUncertain
	}
	if privatefs.Lock(lease) != nil {
		_ = lease.Close()
		return nil, ErrUncertain
	}
	// Existing database only; missing originals must not create replacement state.
	path := filepath.Join(root, "updates.db")
	if privatefs.CheckSystem(path) != nil {
		_ = lease.Close()
		return nil, ErrUncertain
	}
	db, e := sql.Open("sqlite", filepath.ToSlash(path))
	if e != nil {
		_ = lease.Close()
		return nil, ErrUncertain
	}
	db.SetMaxOpenConns(1)
	s := &Store{root: root, db: db, lease: lease}
	s.info, e = os.Stat(root)
	if e == nil {
		_, e = db.ExecContext(ctx, `PRAGMA journal_mode=DELETE;PRAGMA synchronous=FULL;PRAGMA busy_timeout=3000;`)
	}
	if e != nil {
		_ = s.Close()
		return nil, ErrUncertain
	}
	return s, nil
}
func Open(ctx context.Context, root string) (*Store, error) {
	s, e := connect(ctx, root)
	if e != nil {
		return nil, e
	}
	var integrity string
	e = s.db.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&integrity)
	if e == nil && integrity == "ok" {
		_, _, _, e = s.settings(ctx)
	} else {
		e = ErrUncertain
	}
	if e != nil {
		_ = s.Close()
		return nil, ErrUncertain
	}
	if _, e = s.Status(ctx); e != nil {
		_ = s.Close()
		return nil, e
	}
	return s, nil
}
func canonical(raw []byte, v any) bool {
	if len(raw) > 4096 || json.Unmarshal(raw, v) != nil {
		return false
	}
	b, e := json.Marshal(v)
	return e == nil && bytes.Equal(b, raw)
}
func (s *Store) ready() bool {
	st, e := os.Stat(s.root)
	return !s.closed && !s.bad && e == nil && os.SameFile(st, s.info) && privatefs.CheckSystem(s.root) == nil && privatefs.CheckSystem(filepath.Join(s.root, "updates.db")) == nil && privatefs.CheckSystem(filepath.Join(s.root, "lease.lock")) == nil
}
func (s *Store) settings(ctx context.Context) (string, Image, string, error) {
	var binding, high string
	var raw []byte
	var schema int
	var active Image
	e := s.db.QueryRowContext(ctx, `SELECT schema_version,binding,active,high_water FROM settings WHERE id=1`).Scan(&schema, &binding, &raw, &high)
	_, valid := semver(high)
	if e != nil || schema != 1 || !digest(binding) || !canonical(raw, &active) || !active.valid() || !valid || newer(active.Version, high) {
		return "", Image{}, "", ErrUncertain
	}
	return binding, active, high, nil
}
func (s *Store) status(ctx context.Context) (Plan, error) {
	var p Plan
	var raw []byte
	var stage, id, version string
	e := s.db.QueryRowContext(ctx, `SELECT id,version,body,stage FROM plans ORDER BY rowid DESC LIMIT 1`).Scan(&id, &version, &raw, &stage)
	if e == sql.ErrNoRows {
		_, active, high, err := s.settings(ctx)
		if err != nil || high != active.Version {
			return Plan{}, ErrUncertain
		}
		return p, nil
	}
	if e != nil || !canonical(raw, &p) || p.Stage != "prepared" || p.ID.String() != id || p.Target.Image.Version != version {
		return Plan{}, ErrUncertain
	}
	p.Stage = stage
	if !p.valid() {
		return Plan{}, ErrUncertain
	}
	binding, active, high, err := s.settings(ctx)
	expected := p.Before.Image
	if p.Stage == "confirmed" {
		expected = p.Target.Image
	}
	if err != nil || binding != p.Binding || high != p.Target.Image.Version || active != expected {
		return Plan{}, ErrUncertain
	}
	return p, nil
}
func (s *Store) Status(ctx context.Context) (Plan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ready() {
		return Plan{}, ErrUncertain
	}
	return s.status(ctx)
}
func (s *Store) Prepare(ctx context.Context, c Controller, target Image) (Plan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ready() || c == nil || !target.valid() {
		return Plan{}, ErrUncertain
	}
	binding, active, high, e := s.settings(ctx)
	if e != nil || !newer(target.Version, high) || target.Architecture != active.Architecture {
		return Plan{}, ErrUncertain
	}
	previous, e := s.status(ctx)
	if e != nil || previous.ID != uuid.Nil && previous.Stage != "confirmed" && previous.Stage != "rolled_back" {
		return Plan{}, ErrUncertain
	}
	var count int
	if s.db.QueryRowContext(ctx, `SELECT count(*) FROM plans`).Scan(&count) != nil || count >= 32 {
		return Plan{}, ErrUncertain
	}
	obs, e := c.Observe(ctx)
	if e != nil || obs.Binding != binding || obs.Selected.Image != active || !obs.Running || c.Check(ctx, active) != nil || c.Check(ctx, target) != nil {
		return Plan{}, ErrUncertain
	}
	id, e := uuid.NewRandom()
	if e != nil {
		return Plan{}, ErrUncertain
	}
	trial, e := uuid.NewRandom()
	if e != nil {
		return Plan{}, ErrUncertain
	}
	rollback, e := uuid.NewRandom()
	if e != nil {
		return Plan{}, ErrUncertain
	}
	p := Plan{ID: id, Binding: binding, Before: obs.Selected, Target: Selection{Image: target, Trial: trial}, Rollback: Selection{Image: active, Trial: rollback}, Stage: "prepared"}
	if !p.valid() {
		return Plan{}, ErrUncertain
	}
	raw, _ := json.Marshal(p)
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return Plan{}, ErrUncertain
	}
	defer func() { _ = tx.Rollback() }()
	_, e = tx.ExecContext(ctx, `INSERT INTO plans VALUES(?,?,?,?)`, p.ID.String(), target.Version, raw, p.Stage)
	if e == nil {
		_, e = tx.ExecContext(ctx, `UPDATE settings SET high_water=? WHERE id=1`, target.Version)
	}
	if e == nil {
		_, e = tx.ExecContext(ctx, `INSERT INTO events(plan,stage) VALUES(?,?)`, p.ID.String(), p.Stage)
	}
	if e == nil {
		e = tx.Commit()
	}
	if e != nil {
		s.bad = true
		return Plan{}, ErrUncertain
	}
	return p, nil
}
func (s *Store) transition(ctx context.Context, p *Plan, next string, active *Image) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		s.bad = true
		return ErrUncertain
	}
	defer func() { _ = tx.Rollback() }()
	result, e := tx.ExecContext(ctx, `UPDATE plans SET stage=? WHERE id=? AND stage=?`, next, p.ID.String(), p.Stage)
	var n int64
	if e == nil {
		n, e = result.RowsAffected()
	}
	if e == nil && n != 1 {
		e = ErrUncertain
	}
	if e == nil {
		_, e = tx.ExecContext(ctx, `INSERT INTO events(plan,stage) VALUES(?,?)`, p.ID.String(), next)
	}
	if e == nil && active != nil {
		raw, _ := json.Marshal(active)
		_, e = tx.ExecContext(ctx, `UPDATE settings SET active=? WHERE id=1`, raw)
	}
	if e == nil {
		e = tx.Commit()
	}
	if e != nil {
		s.bad = true
		return ErrUncertain
	}
	p.Stage = next
	return nil
}
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrUncertain
	}
	s.closed = true
	if s.db.Close() != nil {
		quarantine.Store(s, true)
		return ErrUncertain
	}
	if s.lease.Close() != nil {
		quarantine.Store(s, true)
		return ErrUncertain
	}
	return nil
}
