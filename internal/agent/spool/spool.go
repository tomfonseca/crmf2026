// Package spool conserves bounded LOCAL-ONLY raw captures. Ready means bytes and
// a local SQLite receipt agree, never coverage, admission, or permission to upload.
package spool

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/parquet-go/parquet-go"
	"github.com/parquet-go/parquet-go/compress/zstd"
	_ "modernc.org/sqlite"
)

const Format = rawsales.Format
const MaxRows = rawsales.MaxRows
const MaxFileBytes = rawsales.MaxFileBytes
const maxDiskBytes int64 = 64 << 20

var (
	ErrPrivate = errors.New("private spool directory unavailable")
	ErrState   = errors.New("spool state uncertain; preserve files and inspect; no retry")
	ErrLimit   = errors.New("local capture limit reached; incomplete capture preserved")
)

// Row is the unchanged textual projection; sharing it does not approve any
// source/window or turn a local receipt into authorization to send.
type Row = rawsales.Row

func FromCells(v [12]*string) Row { return rawsales.FromCells(v) }
func validRow(r Row) bool {
	for _, s := range r.Cells() {
		if s != nil && (len(*s) > 128 || !utf8.ValidString(*s)) {
			return false
		}
	}
	return true
}

type Store struct {
	mu            sync.Mutex
	root          string
	db            *sql.DB
	lease         *os.File
	store         int32
	closed        bool
	schema        int
	active        *Lot
	uncertain     bool
	newFile       func(string) (*os.File, error) // creation seam; defaults to privatefs.NewFile
	syncBatchStep func(string)                   // deterministic local-write cancellation/crash test seam
}
type Receipt struct {
	ID        string `json:"local_id"`
	Sequence  int64  `json:"local_sequence"`
	Rows      int64  `json:"raw_rows"`
	Bytes     int64  `json:"size_bytes"`
	SHA256    string `json:"sha256"`
	Format    string `json:"local_format"`
	LocalOnly bool   `json:"local_only"`
}
type Lot struct {
	store   *Store
	id      string
	seq     int64
	file    *os.File
	writer  *parquet.GenericWriter[Row]
	rows    int64
	stopped bool
	failed  bool
}
type limiter struct {
	w io.Writer
	n int64
}

func (l *limiter) Write(b []byte) (int, error) {
	if int64(len(b)) > MaxFileBytes-l.n {
		return 0, ErrLimit
	}
	n, e := l.w.Write(b)
	l.n += int64(n)
	return n, e
}

// Create never adopts a directory. ACL failure leaves it for explicit inspection.
func Create(ctx context.Context, root string, store int32) (*Store, error) {
	if store <= 0 {
		return nil, ErrState
	}
	root, e := filepath.Abs(root)
	if e != nil {
		return nil, ErrState
	}
	if e := makePrivateDirectory(root); e != nil {
		return nil, e
	}
	f, e := privatefs.NewFile(filepath.Join(root, "lease.lock"))
	if e != nil {
		return nil, privatefs.Diagnose("spool_criar", ErrState, e)
	}
	marker := spoolMarker(store)
	n, we := f.WriteString(marker)
	se := f.Sync()
	ce := f.Close()
	if we != nil || n != len(marker) || se != nil || ce != nil {
		return nil, ErrState
	}
	return open(ctx, root, store, true, false)
}
func spoolMarker(store int32) string {
	return fmt.Sprintf("CRMF/local-spool/v1\n%d\n%s\n", store, Format)
}
func Open(ctx context.Context, root string, store int32) (*Store, error) {
	return open(ctx, root, store, false, false)
}
func open(ctx context.Context, root string, store int32, create, readOnly bool) (*Store, error) {
	root, e := filepath.Abs(root)
	if e != nil || store <= 0 {
		return nil, ErrPrivate
	}
	if e := checkPrivate(root); e != nil {
		return nil, e
	}
	if !create {
		if e := checkPrivate(filepath.Join(root, "state.db")); e != nil {
			return nil, privatefs.Diagnose("spool_abrir", ErrState, e)
		}
	}
	lease, e := os.OpenFile(filepath.Join(root, "lease.lock"), os.O_RDWR, 0600)
	if e != nil {
		return nil, privatefs.Diagnose("spool_abrir", ErrState, e)
	}
	if e := checkPrivate(lease.Name()); e != nil {
		_ = lease.Close()
		return nil, privatefs.Diagnose("spool_abrir", ErrState, e)
	}
	if e := lockFile(lease); e != nil {
		_ = lease.Close()
		return nil, privatefs.Diagnose("spool_abrir", ErrState, e)
	}
	marker := spoolMarker(store)
	st, err := lease.Stat()
	buf := make([]byte, len(marker))
	if err != nil || st.Size() != int64(len(marker)) {
		_ = lease.Close()
		return nil, ErrState
	}
	if _, err = lease.ReadAt(buf, 0); err != nil || string(buf) != marker {
		_ = lease.Close()
		return nil, ErrState
	}
	if create {
		// SQLite's Unix default creation mode can be 0644. Create this new file
		// exclusively as 0600 first; journals inherit the database's private mode.
		f, err := privatefs.NewFile(filepath.Join(root, "state.db"))
		if err != nil {
			_ = lease.Close()
			return nil, ErrState
		}
		if f.Close() != nil {
			_ = lease.Close()
			return nil, ErrState
		}
	}
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(root, "state.db"))}
	if filepath.VolumeName(root) != "" {
		uri.Path = "/" + uri.Path
	}
	q := uri.Query()
	if !create {
		mode := "rw"
		if readOnly {
			mode = "ro"
		}
		q.Set("mode", mode)
	}
	q.Add("_pragma", "busy_timeout(1000)")
	q.Add("_pragma", "synchronous(FULL)")
	if create {
		q.Add("_pragma", "journal_mode(DELETE)")
	}
	uri.RawQuery = q.Encode()
	db, e := sql.Open("sqlite", uri.String())
	if e != nil {
		_ = lease.Close()
		return nil, ErrState
	}
	db.SetMaxOpenConns(1)
	s := &Store{root: root, store: store, db: db, lease: lease, newFile: privatefs.NewFile}
	ok := false
	defer func() {
		if !ok {
			_ = s.Close()
		}
	}()
	if create {
		_, e = db.ExecContext(ctx, `CREATE TABLE identity (version INTEGER NOT NULL, source_store INTEGER NOT NULL, format TEXT NOT NULL); CREATE TABLE lots (seq INTEGER PRIMARY KEY AUTOINCREMENT, id TEXT NOT NULL UNIQUE, day TEXT NOT NULL, state TEXT NOT NULL CHECK(state IN ('reading','ready')), rows INTEGER NOT NULL DEFAULT 0, bytes INTEGER NOT NULL DEFAULT 0, sha TEXT NOT NULL DEFAULT ''); CREATE UNIQUE INDEX one_read ON lots(state) WHERE state='reading';`)
		if e != nil {
			return nil, ErrState
		}
		if _, e = db.ExecContext(ctx, "INSERT INTO identity VALUES(1,?,?)", store, Format); e != nil {
			return nil, ErrState
		}
	}
	var version, gotStore int
	var format, integrity, journal string
	if db.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journal) != nil || journal != "delete" {
		return nil, ErrState
	}
	if db.QueryRowContext(ctx, "SELECT version,source_store,format FROM identity").Scan(&version, &gotStore, &format) != nil || (version != 1 && version != 2 && version != 3 && version != 4 && version != 5 && version != 6) || int32(gotStore) != store || format != Format {
		return nil, ErrState
	}
	s.schema = version
	if db.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&integrity) != nil || integrity != "ok" {
		return nil, ErrState
	}
	if !readOnly && s.recoverSyncGC(ctx) != nil {
		return nil, ErrState
	}
	if e := s.budget(ctx); e != nil {
		return nil, privatefs.Diagnose("spool_abrir", ErrState, e)
	}
	if s.schema >= 5 {
		if _, e = s.syncState(ctx); e != nil {
			return nil, ErrState
		}
	}
	if _, e = s.transferRecords(ctx); e != nil {
		return nil, ErrState
	}
	if _, e = s.inlineRecords(ctx); e != nil {
		return nil, ErrState
	}
	if !readOnly {
		if e := s.recoverMissingEmpty(ctx); e != nil {
			return nil, e
		}
	}
	ok = true
	return s, nil
}
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		if s.active != nil {
			return ErrState
		}
		return nil
	}
	s.closed = true
	// Quiesce the producer BEFORE releasing the lease. A close/flush error keeps
	// the lease held until process exit, never allowing concurrent abandonment.
	if s.active != nil {
		if s.active.stop() != nil {
			s.uncertain = true
			return ErrState
		}
	}
	e := s.db.Close()
	le := s.lease.Close()
	if e != nil || le != nil {
		return ErrState
	}
	return nil
}
func (s *Store) budget(ctx context.Context, reserve ...int64) error {
	limit := maxDiskBytes
	if len(reserve) > 0 {
		limit -= reserve[0]
	}
	entries, e := os.ReadDir(s.root)
	if e != nil || len(entries) > 132 {
		return ErrLimit
	}
	var n int64
	files := map[string]int64{}
	for _, entry := range entries {
		path := filepath.Join(s.root, entry.Name())
		st, e := os.Lstat(path)
		if e != nil || !st.Mode().IsRegular() {
			return privatefs.Diagnose("spool_verificar", ErrPrivate, e)
		}
		if e := checkPrivate(path); e != nil {
			return e
		}
		name := entry.Name()
		if name != "state.db" && name != "state.db-journal" && name != "lease.lock" && (len(name) != 40 || !strings.HasSuffix(name, ".parquet")) {
			return ErrState
		}
		n += st.Size()
		if strings.HasSuffix(name, ".parquet") {
			files[strings.TrimSuffix(name, ".parquet")] = st.Size()
		}
		if n > limit {
			return ErrLimit
		}
	}
	rows, e := s.db.QueryContext(ctx, s.catalogSQL())
	if e != nil {
		return ErrState
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		count++
		var id, day, state, digest, abandonment string
		var seq, rawRows, size int64
		if count > 128 || rows.Scan(&id, &seq, &day, &state, &rawRows, &size, &digest, &abandonment) != nil {
			return ErrState
		}
		raw, err := hex.DecodeString(id)
		if err != nil || len(raw) != 16 || id != hex.EncodeToString(raw) {
			return ErrState
		}
		actual, exists := files[id]
		delete(files, id)
		if state == "reading" {
			if rawRows != 0 || size != 0 || digest != "" {
				return ErrState
			}
			if abandonment != "" {
				obs, err := s.observe(id)
				if err != nil || !validDigest(abandonment) || observationDigest(s.store, id, seq, day, obs) != abandonment {
					return ErrState
				}
			}
			continue
		}
		if abandonment != "" {
			return ErrState
		}
		if state != "ready" || !exists || size != actual || size < 1 || size > MaxFileBytes {
			return ErrState
		}
		f, err := os.Open(filepath.Join(s.root, id+".parquet"))
		if err != nil {
			return ErrState
		}
		h := sha256.New()
		read, err := io.Copy(h, io.LimitReader(f, MaxFileBytes+1))
		ce := f.Close()
		if err != nil || ce != nil || read != size || hex.EncodeToString(h.Sum(nil)) != digest {
			return ErrState
		}
	}
	if rows.Err() != nil || rows.Close() != nil || len(files) != 0 {
		return ErrState
	}
	return nil
}

// Begin allocates a fresh local identity BEFORE source I/O. Any non-abandoned
// incomplete lot blocks Begin, including after reopening. No page resume/reset.
func (s *Store) SourceStore() int32 { return s.store }
func (s *Store) Begin(ctx context.Context, day string) (*Lot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.uncertain || s.active != nil {
		return nil, ErrState
	}
	if e := s.budget(ctx, MaxFileBytes+(1<<20)); e != nil {
		return nil, privatefs.Diagnose("spool_criar_lote", ErrState, e)
	}
	d, e := time.Parse("2006-01-02", day)
	if e != nil || len(day) != 10 || d.Year() < 2000 || d.Year() > 2100 {
		return nil, ErrState
	}
	var count, pending int
	pendingQuery := "SELECT COUNT(*),COALESCE(SUM(state='reading'),0) FROM lots"
	if s.schema >= 2 {
		pendingQuery = "SELECT COUNT(*),COALESCE(SUM(state='reading' AND abandonment=''),0) FROM lots"
	}
	if s.db.QueryRowContext(ctx, pendingQuery).Scan(&count, &pending) != nil || pending != 0 || count >= 128 {
		return nil, ErrState
	}
	raw := make([]byte, 16)
	if _, e = rand.Read(raw); e != nil {
		return nil, ErrState
	}
	id := hex.EncodeToString(raw)
	// No catalog identity may survive a failure to create its private artifact.
	// A crash before catalog commit leaves an orphan, which budget refuses;
	// it never becomes a ready lot or authorizes reading/retrying source data.
	f, e := s.newFile(filepath.Join(s.root, id+".parquet"))
	if e != nil {
		return nil, privatefs.Diagnose("spool_criar_lote", ErrState, e)
	}
	if e := checkPrivate(f.Name()); e != nil {
		_ = f.Close()
		return nil, privatefs.Diagnose("spool_criar_lote", ErrPrivate, e)
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		_ = f.Close()
		_ = os.Remove(f.Name())
		return nil, ErrState
	}
	committing := false
	defer func() {
		if !committing {
			_ = f.Close()
			if tx.Rollback() == nil {
				_ = os.Remove(f.Name())
			} else {
				s.uncertain = true
			}
		}
	}()
	result, e := tx.ExecContext(ctx, "INSERT INTO lots(id,day,state) VALUES(?,?,'reading')", id, day)
	if e != nil {
		return nil, ErrState
	}
	seq, e := result.LastInsertId()
	if e != nil {
		return nil, ErrState
	}
	committing = true
	if tx.Commit() != nil {
		_ = f.Close()
		s.uncertain = true // preserve artifact on uncertain commit
		return nil, ErrState
	}
	writer := parquet.NewGenericWriter[Row](&limiter{w: f}, parquet.Compression(&zstd.Codec{}), parquet.MaxRowsPerRowGroup(200), parquet.KeyValueMetadata("crmf.local.format", Format))
	lot := &Lot{store: s, id: id, seq: seq, file: f, writer: writer}
	s.active = lot
	return lot, nil
}
func (l *Lot) Append(ctx context.Context, rows []Row) (err error) {
	l.store.mu.Lock()
	defer l.store.mu.Unlock()
	defer func() {
		if err != nil {
			l.failed = true
		}
	}()
	if l.failed || l.stopped || l.store.closed || l.store.uncertain || ctx.Err() != nil || len(rows) > 200 || int64(len(rows))+l.rows > MaxRows {
		return ErrLimit
	}
	for _, r := range rows {
		if !validRow(r) {
			return ErrLimit
		}
	}
	n, e := l.writer.Write(rows)
	l.rows += int64(n)
	if e != nil || n != len(rows) || l.writer.Flush() != nil || l.file.Sync() != nil || ctx.Err() != nil {
		return ErrState
	}
	return nil
}

// Stop conserves partial bytes; it NEVER changes SQLite to ready.
func (l *Lot) Stop() error { l.store.mu.Lock(); defer l.store.mu.Unlock(); return l.stop() }
func (l *Lot) stop() error {
	if l.stopped {
		return nil
	}
	l.stopped = true
	e := l.writer.Close()
	se := l.file.Sync()
	ce := l.file.Close()
	if e != nil || se != nil || ce != nil {
		return ErrState
	}
	if l.store.active == l {
		l.store.active = nil
	}
	return nil
}

// Seal must be called ONLY after source EOF, catalog recheck and confirmed source
// ROLLBACK. File close+fsync precede the SQLite ready commit; not a cross-FS txn.
func (l *Lot) Seal(ctx context.Context) (receipt Receipt, err error) {
	l.store.mu.Lock()
	defer l.store.mu.Unlock()
	defer func() {
		if err != nil {
			l.failed = true
		}
	}()
	var zero Receipt
	if l.failed || l.store.closed || l.store.uncertain || l.stopped || ctx.Err() != nil || l.stop() != nil {
		return zero, ErrState
	}
	f, e := os.Open(l.file.Name())
	if e != nil {
		return zero, ErrState
	}
	data, e := io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
	ce := f.Close()
	if ce != nil {
		return zero, ErrState
	}
	if e != nil || int64(len(data)) > MaxFileBytes {
		return zero, ErrState
	}
	sha := sha256.Sum256(data)
	digest := hex.EncodeToString(sha[:])
	if verify(data, l.rows) != nil {
		return zero, ErrState
	}
	result, e := l.store.db.ExecContext(ctx, "UPDATE lots SET state='ready',rows=?,bytes=?,sha=? WHERE id=? AND state='reading'", l.rows, len(data), digest, l.id)
	if e != nil {
		return zero, ErrState
	}
	n, e := result.RowsAffected()
	if e != nil || n != 1 || ctx.Err() != nil {
		return zero, ErrState
	}
	return Receipt{ID: l.id, Sequence: l.seq, Rows: l.rows, Bytes: int64(len(data)), SHA256: digest, Format: Format, LocalOnly: true}, nil
}

// ReadReady rechecks bytes BEFORE returning an owned bounded payload. Missing,
// changed or corrupt files are errors, never healed or adopted automatically.
func (s *Store) ReadReady(ctx context.Context, id string) (Receipt, []byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readReady(ctx, id)
}
func (s *Store) readReady(ctx context.Context, id string) (Receipt, []byte, error) {
	var zero Receipt
	raw, e := hex.DecodeString(id)
	if e != nil || len(raw) != 16 || id != hex.EncodeToString(raw) || s.closed || s.uncertain {
		return zero, nil, ErrState
	}
	r := Receipt{ID: id, Format: Format, LocalOnly: true}
	var state string
	if s.db.QueryRowContext(ctx, "SELECT seq,state,rows,bytes,sha FROM lots WHERE id=?", id).Scan(&r.Sequence, &state, &r.Rows, &r.Bytes, &r.SHA256) != nil || state != "ready" || r.Bytes < 1 || r.Bytes > MaxFileBytes || r.Rows < 0 || r.Rows > MaxRows {
		return zero, nil, ErrState
	}
	path := filepath.Join(s.root, id+".parquet")
	if checkPrivate(path) != nil {
		return zero, nil, ErrPrivate
	}
	f, e := os.Open(path)
	if e != nil {
		return zero, nil, ErrState
	}
	data, e := io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
	closeErr := f.Close()
	sum := sha256.Sum256(data)
	if e != nil || closeErr != nil || int64(len(data)) != r.Bytes || hex.EncodeToString(sum[:]) != r.SHA256 || verify(data, r.Rows) != nil || ctx.Err() != nil {
		return zero, nil, ErrState
	}
	return r, data, nil
}
func verify(data []byte, rows int64) error {
	if len(data) < 12 || int64(len(data)) > MaxFileBytes || rows < 0 || rows > MaxRows {
		return ErrState
	}
	file, e := parquet.OpenFile(bytes.NewReader(data), int64(len(data)))
	if e != nil || file.NumRows() != rows || file.Schema().String() != parquet.SchemaOf(new(Row)).String() {
		return ErrState
	}
	values, e := parquet.Read[Row](bytes.NewReader(data), int64(len(data)))
	if e != nil || int64(len(values)) != rows {
		return ErrState
	}
	for _, r := range values {
		if !validRow(r) {
			return ErrState
		}
	}
	return nil
}

// Description intentionally carries no endpoints, credentials, cells or grants.
func (s *Store) Description() string {
	return fmt.Sprintf("local-only spool for source store %d", s.store)
}
