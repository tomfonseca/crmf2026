package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/agent/release"
	"github.com/google/uuid"
)

const MaxStagedImages = 16
const MaxStagedBytes int64 = 512 << 20

type Staged struct {
	ID    uuid.UUID
	Image Image
	Phase string
}
type stageConfig struct {
	Schema                                     int
	CodeRoot, Binding, PublicKey, Architecture string
}

// Stager conserves incomplete bytes/IDs/reservations. It never selects a service,
// deletes versions or reopens a body. Roots are NEW, separate and non-overlapping.
type Stager struct {
	mu                 sync.Mutex
	root               string
	config             stageConfig
	public             ed25519.PublicKey
	db                 *sql.DB
	lease              *os.File
	rootInfo, codeInfo os.FileInfo
	bad, closed        bool
	authenticode       func(string) error // native external OS seam; no public override
}

func stageConfiguration(meta, code, binding string, public ed25519.PublicKey, arch string) (stageConfig, bool) {
	if !filepath.IsAbs(meta) || !filepath.IsAbs(code) || !digest(binding) || len(public) != 32 || (arch != "amd64" && arch != "386") {
		return stageConfig{}, false
	}
	meta = filepath.Clean(meta)
	code = filepath.Clean(code)
	a, b := strings.ToLower(meta), strings.ToLower(code)
	if a == b || strings.HasPrefix(a, b+string(filepath.Separator)) || strings.HasPrefix(b, a+string(filepath.Separator)) {
		return stageConfig{}, false
	}
	return stageConfig{1, code, binding, base64.RawURLEncoding.EncodeToString(public), arch}, true
}
func writeStageFile(path string, raw []byte) error {
	f, e := privatefs.NewSystemFile(path)
	if e != nil {
		return ErrUncertain
	}
	_, e = f.Write(raw)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil || ce != nil {
		return ErrUncertain
	}
	return nil
}
func CreateStager(ctx context.Context, meta, code, binding string, public ed25519.PublicKey, arch string) (*Stager, error) {
	cfg, ok := stageConfiguration(meta, code, binding, public, arch)
	if !ok || ctx.Err() != nil || privatefs.CreateSystem(meta) != nil {
		return nil, ErrUncertain
	}
	// Any subsequent failure preserves partial initialization; no adoption/reset.
	if privatefs.CreateCodeDirectory(cfg.CodeRoot) != nil {
		return nil, ErrUncertain
	}
	raw, _ := json.Marshal(cfg)
	for _, file := range []struct {
		name string
		data []byte
	}{{"stager.json", raw}, {"lease.lock", []byte("CRMF/release-staging/v1\n")}, {"catalog.db", nil}} {
		if writeStageFile(filepath.Join(meta, file.name), file.data) != nil {
			return nil, ErrUncertain
		}
	}
	s, e := connectStager(ctx, meta, cfg, public)
	if e != nil {
		return nil, e
	}
	_, e = s.db.ExecContext(ctx, `CREATE TABLE identity(version INTEGER NOT NULL CHECK(version=1));INSERT INTO identity VALUES(1);CREATE TABLE images(id TEXT PRIMARY KEY,version TEXT NOT NULL UNIQUE,current_version TEXT NOT NULL,manifest BLOB NOT NULL,bytes INTEGER NOT NULL CHECK(bytes>0),phase TEXT NOT NULL CHECK(phase IN ('receiving','sealed','publish_attempted','published')));`)
	if e != nil {
		s.bad = true
		_ = s.Close()
		return nil, ErrUncertain
	}
	return s, nil
}
func connectStager(ctx context.Context, root string, cfg stageConfig, public ed25519.PublicKey) (*Stager, error) {
	if privatefs.CheckSystem(root) != nil || privatefs.CheckPublicCode(cfg.CodeRoot) != nil {
		return nil, ErrUncertain
	}
	for _, name := range []string{"stager.json", "lease.lock", "catalog.db"} {
		if privatefs.CheckSystem(filepath.Join(root, name)) != nil {
			return nil, ErrUncertain
		}
	}
	configPath := filepath.Join(root, "stager.json")
	info, e := os.Stat(configPath)
	if e != nil || info.Size() > 4096 {
		return nil, ErrUncertain
	}
	raw, e := os.ReadFile(configPath)
	expected, _ := json.Marshal(cfg)
	if e != nil || !bytes.Equal(raw, expected) {
		return nil, ErrUncertain
	}
	marker := filepath.Join(root, "lease.lock")
	info, e = os.Stat(marker)
	if e != nil || info.Size() != int64(len("CRMF/release-staging/v1\n")) {
		return nil, ErrUncertain
	}
	raw, e = os.ReadFile(marker)
	if e != nil || string(raw) != "CRMF/release-staging/v1\n" {
		return nil, ErrUncertain
	}
	lease, e := os.OpenFile(marker, os.O_RDWR, 0)
	if e != nil {
		return nil, ErrUncertain
	}
	if privatefs.Lock(lease) != nil {
		_ = lease.Close()
		return nil, ErrUncertain
	}
	db, e := sql.Open("sqlite", sqliteExistingURI(filepath.Join(root, "catalog.db")))
	if e != nil {
		_ = lease.Close()
		return nil, ErrUncertain
	}
	db.SetMaxOpenConns(1)
	s := &Stager{root: root, config: cfg, public: append(ed25519.PublicKey(nil), public...), db: db, lease: lease, authenticode: release.Authenticode}
	s.rootInfo, e = os.Stat(root)
	if e == nil {
		s.codeInfo, e = os.Stat(cfg.CodeRoot)
	}
	if e == nil {
		_, e = db.ExecContext(ctx, `PRAGMA busy_timeout=1000;PRAGMA synchronous=FULL;PRAGMA journal_mode=DELETE;`)
	}
	if e != nil {
		_ = s.Close()
		return nil, ErrUncertain
	}
	return s, nil
}
func OpenStager(ctx context.Context, meta, code, binding string, public ed25519.PublicKey, arch string) (*Stager, error) {
	cfg, ok := stageConfiguration(meta, code, binding, public, arch)
	if !ok {
		return nil, ErrUncertain
	}
	s, e := connectStager(ctx, meta, cfg, public)
	if e != nil {
		return nil, e
	}
	var integrity string
	var count, version int
	if s.db.QueryRowContext(ctx, `PRAGMA quick_check`).Scan(&integrity) != nil || integrity != "ok" || s.db.QueryRowContext(ctx, `SELECT count(*),min(version) FROM identity`).Scan(&count, &version) != nil || count != 1 || version != 1 {
		_ = s.Close()
		return nil, ErrUncertain
	}
	if _, e = s.Inspect(ctx); e != nil {
		_ = s.Close()
		return nil, e
	}
	return s, nil
}
func (s *Stager) ready() bool {
	if s.closed || s.bad || privatefs.CheckSystem(s.root) != nil || privatefs.CheckPublicCode(s.config.CodeRoot) != nil {
		return false
	}
	a, e := os.Stat(s.root)
	if e != nil || !os.SameFile(a, s.rootInfo) {
		return false
	}
	b, e := os.Stat(s.config.CodeRoot)
	if e != nil || !os.SameFile(b, s.codeInfo) {
		return false
	}
	for _, name := range []string{"catalog.db", "stager.json", "lease.lock"} {
		if privatefs.CheckSystem(filepath.Join(s.root, name)) != nil {
			return false
		}
	}
	return true
}

type stageRecord struct {
	Staged
	current  string
	manifest []byte
}

func (s *Stager) records(ctx context.Context) ([]stageRecord, error) {
	rows, e := s.db.QueryContext(ctx, `SELECT id,version,current_version,manifest,bytes,phase FROM images ORDER BY rowid`)
	if e != nil {
		return nil, ErrUncertain
	}
	defer func() { _ = rows.Close() }()
	var records []stageRecord
	var total int64
	for rows.Next() {
		var id, version string
		var r stageRecord
		var size int64
		if rows.Scan(&id, &version, &r.current, &r.manifest, &size, &r.Phase) != nil {
			return nil, ErrUncertain
		}
		parsed, err := uuid.Parse(id)
		if err != nil || parsed == uuid.Nil || parsed.String() != id {
			return nil, ErrUncertain
		}
		r.ID = parsed
		m, err := release.VerifyDescriptor(r.manifest, s.public, r.current, "agent", s.config.Architecture)
		if err != nil || m.Schema != 2 || m.Version != version || m.Size != size {
			return nil, ErrUncertain
		}
		r.Image = Image{m.Version, m.SHA256, m.Size, m.Architecture, m.ManagedStateSchema, m.MaxSpoolSchema}
		if !r.Image.valid() {
			return nil, ErrUncertain
		}
		switch r.Phase {
		case "receiving", "sealed", "publish_attempted", "published":
		default:
			return nil, ErrUncertain
		}
		total += size
		records = append(records, r)
		if len(records) > MaxStagedImages || total > MaxStagedBytes {
			return nil, ErrUncertain
		}
	}
	if rows.Err() != nil {
		return nil, ErrUncertain
	}
	return records, nil
}
func (s *Stager) inventory(records []stageRecord) error {
	entries, e := os.ReadDir(s.root)
	if e != nil {
		return ErrUncertain
	}
	for _, entry := range entries {
		switch entry.Name() {
		case "catalog.db", "catalog.db-journal", "lease.lock", "stager.json":
		default:
			return ErrUncertain
		}
		if privatefs.CheckSystem(filepath.Join(s.root, entry.Name())) != nil {
			return ErrUncertain
		}
	}
	known := map[string]stageRecord{}
	seen := map[string]bool{}
	for _, r := range records {
		known[r.Image.Version] = r
	}
	entries, e = os.ReadDir(s.config.CodeRoot)
	if e != nil {
		return ErrUncertain
	}
	for _, entry := range entries {
		record, exists := known[entry.Name()]
		seen[entry.Name()] = true
		if !entry.IsDir() || !exists || privatefs.CheckCode(filepath.Join(s.config.CodeRoot, entry.Name())) != nil {
			return ErrUncertain
		}
		dir := filepath.Join(s.config.CodeRoot, entry.Name())
		if (record.Phase == "receiving" || record.Phase == "sealed") && privatefs.CheckSystem(dir) != nil {
			return ErrUncertain
		}
		if record.Phase == "published" && privatefs.CheckPublicCode(dir) != nil {
			return ErrUncertain
		}
		children, err := os.ReadDir(filepath.Join(s.config.CodeRoot, entry.Name()))
		if err != nil {
			return ErrUncertain
		}
		if record.Phase != "receiving" && len(children) != 2 {
			return ErrUncertain
		}
		for _, child := range children {
			path := filepath.Join(dir, child.Name())
			if (record.Phase == "receiving" || record.Phase == "sealed") && privatefs.CheckSystem(path) != nil {
				return ErrUncertain
			}
			if record.Phase == "published" && privatefs.CheckPublicCode(path) != nil {
				return ErrUncertain
			}
			if child.IsDir() || (child.Name() != "agent.exe" && child.Name() != "release.json") || privatefs.CheckCode(path) != nil {
				return ErrUncertain
			}
		}
	}
	for _, record := range records {
		if record.Phase != "receiving" && !seen[record.Image.Version] {
			return ErrUncertain
		}
	}
	return nil
}
func (s *Stager) Inspect(ctx context.Context) ([]Staged, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ready() {
		return nil, ErrUncertain
	}
	rows, e := s.records(ctx)
	if e != nil || s.inventory(rows) != nil {
		return nil, ErrUncertain
	}
	out := make([]Staged, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.Staged)
	}
	return out, nil
}
func (s *Stager) phase(ctx context.Context, id uuid.UUID, from, to string) error {
	result, e := s.db.ExecContext(ctx, `UPDATE images SET phase=? WHERE id=? AND phase=?`, to, id.String(), from)
	var n int64
	if e == nil {
		n, e = result.RowsAffected()
	}
	if e != nil || n != 1 {
		s.bad = true
		return ErrUncertain
	}
	return nil
}

type stageReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r stageReader) Read(p []byte) (int, error) {
	if r.ctx.Err() != nil {
		return 0, r.ctx.Err()
	}
	return r.reader.Read(p)
}

// Stage authenticates the v2 descriptor BEFORE reserving quota/reading the body.
// The caller owns/sets read deadlines on body; context cannot interrupt arbitrary
// blocking native Readers. No network retries, resumable pages or deletion here.
func (s *Stager) Stage(ctx context.Context, manifest []byte, body io.Reader, current string) (Staged, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var zero Staged
	if !s.ready() || ctx.Err() != nil || body == nil {
		return zero, ErrUncertain
	}
	manifest = bytes.Clone(manifest)
	m, e := release.VerifyDescriptor(manifest, s.public, current, "agent", s.config.Architecture)
	if e != nil || m.Schema != 2 {
		return zero, ErrUncertain
	}
	rows, e := s.records(ctx)
	if e != nil || s.inventory(rows) != nil {
		return zero, ErrUncertain
	}
	var used int64
	for _, r := range rows {
		used += r.Image.Bytes
		if r.Image.Version == m.Version {
			return zero, ErrUncertain
		}
	}
	if len(rows) >= MaxStagedImages || used+m.Size > MaxStagedBytes {
		return zero, ErrUncertain
	}
	id, e := uuid.NewRandom()
	if e != nil {
		return zero, ErrUncertain
	}
	_, e = s.db.ExecContext(ctx, `INSERT INTO images VALUES(?,?,?,?,?,'receiving')`, id.String(), m.Version, current, manifest, m.Size)
	if e != nil {
		s.bad = true
		return zero, ErrUncertain
	}
	dir := filepath.Join(s.config.CodeRoot, m.Version)
	if privatefs.CreateSystem(dir) != nil {
		return zero, ErrUncertain
	}
	if writeStageFile(filepath.Join(dir, "release.json"), manifest) != nil {
		return zero, ErrUncertain
	}
	f, e := privatefs.NewSystemFile(filepath.Join(dir, "agent.exe"))
	if e != nil {
		return zero, ErrUncertain
	}
	reader := stageReader{ctx, body}
	_, e = io.CopyN(f, reader, m.Size)
	if e == nil {
		var extra [1]byte
		var n int
		n, e = io.ReadFull(reader, extra[:])
		if n == 0 && e == io.EOF {
			e = nil
		} else {
			e = ErrUncertain
		}
	}
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil || ce != nil || ctx.Err() != nil {
		return zero, ErrUncertain
	}
	if _, e = admitWith(ctx, filepath.Join(dir, "agent.exe"), filepath.Join(dir, "release.json"), s.public, s.authenticode); e != nil {
		return zero, ErrUncertain
	}
	if s.phase(ctx, id, "receiving", "sealed") != nil {
		return zero, ErrUncertain
	}
	return Staged{id, Image{m.Version, m.SHA256, m.Size, m.Architecture, m.ManagedStateSchema, m.MaxSpoolSchema}, "sealed"}, nil
}
func (s *Stager) find(ctx context.Context, id uuid.UUID) (stageRecord, error) {
	if !s.ready() || id == uuid.Nil {
		return stageRecord{}, ErrUncertain
	}
	rows, e := s.records(ctx)
	if e != nil || s.inventory(rows) != nil {
		return stageRecord{}, ErrUncertain
	}
	for _, r := range rows {
		if r.ID == id {
			return r, nil
		}
	}
	return stageRecord{}, ErrUncertain
}
func (s *Stager) admitted(ctx context.Context, r stageRecord) (AdmittedImage, error) {
	dir := filepath.Join(s.config.CodeRoot, r.Image.Version)
	a, e := admitWith(ctx, filepath.Join(dir, "agent.exe"), filepath.Join(dir, "release.json"), s.public, s.authenticode)
	if e != nil || a.image != r.Image || !bytes.Equal(a.manifest, r.manifest) {
		return AdmittedImage{}, ErrUncertain
	}
	return a, nil
}
func (s *Stager) published(ctx context.Context, r stageRecord) (AdmittedImage, error) {
	dir := filepath.Join(s.config.CodeRoot, r.Image.Version)
	for _, path := range []string{dir, filepath.Join(dir, "agent.exe"), filepath.Join(dir, "release.json")} {
		if privatefs.CheckPublicCode(path) != nil {
			return AdmittedImage{}, ErrUncertain
		}
	}
	return s.admitted(ctx, r)
}

// Publish is single-attempt. Partial ACL publication is never repeated/healed.
func (s *Stager) Publish(ctx context.Context, id uuid.UUID) (AdmittedImage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, e := s.find(ctx, id)
	if e != nil || r.Phase != "sealed" {
		return AdmittedImage{}, ErrUncertain
	}
	if _, e = s.admitted(ctx, r); e != nil {
		return AdmittedImage{}, ErrUncertain
	}
	dir := filepath.Join(s.config.CodeRoot, r.Image.Version)
	paths := []string{filepath.Join(dir, "agent.exe"), filepath.Join(dir, "release.json"), dir}
	for _, path := range paths {
		if privatefs.CheckSystem(path) != nil {
			return AdmittedImage{}, ErrUncertain
		}
	}
	if s.phase(ctx, id, "sealed", "publish_attempted") != nil {
		return AdmittedImage{}, ErrUncertain
	}
	for _, path := range paths {
		if ctx.Err() != nil || privatefs.PublishCode(path) != nil {
			return AdmittedImage{}, ErrUncertain
		}
	}
	a, e := s.published(ctx, r)
	if e != nil || s.phase(ctx, id, "publish_attempted", "published") != nil {
		return AdmittedImage{}, ErrUncertain
	}
	return a, nil
}

// ConfirmPublished is explicit, read-only on files/ACLs, and requires complete
// positive signature/hash/PE/Authenticode/publication evidence. No missing adoption.
func (s *Stager) ConfirmPublished(ctx context.Context, id uuid.UUID) (AdmittedImage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, e := s.find(ctx, id)
	if e != nil || r.Phase != "publish_attempted" {
		return AdmittedImage{}, ErrUncertain
	}
	a, e := s.published(ctx, r)
	if e != nil || s.phase(ctx, id, "publish_attempted", "published") != nil {
		return AdmittedImage{}, ErrUncertain
	}
	return a, nil
}
func (s *Stager) Published(ctx context.Context, id uuid.UUID) (AdmittedImage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, e := s.find(ctx, id)
	if e != nil || r.Phase != "published" {
		return AdmittedImage{}, ErrUncertain
	}
	return s.published(ctx, r)
}
func (s *Stager) Close() error {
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
