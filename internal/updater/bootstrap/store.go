package bootstrap

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/crmf/crmf/internal/agent/custody"
	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/shared/installprotocol"
	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

const leaseMarker = "CRMF/updater-bootstrap/v1\n"
const keyDomain = "CRMF/updater-identity/v1\x00"
const maxBootstrapRecord = 32768

type configuration struct {
	Schema         int       `json:"schema_version"`
	InstallationID uuid.UUID `json:"installation_id"`
	Profile        Profile   `json:"profile"`
	PublicKey      string    `json:"public_key"`
	SealedSHA256   string    `json:"sealed_sha256"`
}
type record struct {
	Status        Status        `json:"status"`
	Pending       *Heartbeat    `json:"pending"`
	Attempted     bool          `json:"attempted"`
	LastReceipt   *Receipt      `json:"last_receipt"`
	FirstReceipt  *Receipt      `json:"first_receipt"`
	NativeEffects []Effect      `json:"native_effects,omitempty"`
	JourneyPlans  *JourneyPlans `json:"journey_plans,omitempty"`
}
type vault struct {
	seal, open func(uuid.UUID, []byte) ([]byte, error)
}

func nativeVault() vault { return vault{custody.Seal, custody.Open} }

// Store holds an exclusive process lease. The service opens it for one bounded
// observation and closes it between cycles so the installer can record progress.
type Store struct {
	mu          sync.Mutex
	root        string
	info        os.FileInfo
	config      configuration
	configBytes []byte
	db          *sql.DB
	lease       *os.File
	parents     *privatefs.ParentLease
	vault       vault
	bad, closed bool
	closeErr    error
}

var quarantined sync.Map

func digest(b []byte) string { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:]) }
func writeNew(path string, b []byte) error {
	f, e := privatefs.NewSystemFile(path)
	if e != nil {
		return ErrState
	}
	_, we := f.Write(b)
	se := f.Sync()
	ce := f.Close()
	if we != nil || se != nil || ce != nil || privatefs.CheckSystem(path) != nil {
		return ErrState
	}
	return nil
}
func readPrivate(path string, max int64) ([]byte, error) {
	if privatefs.CheckSystem(path) != nil {
		return nil, ErrState
	}
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() || st.Size() < 1 || st.Size() > max {
		return nil, ErrState
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, ErrState
	}
	defer f.Close()
	actual, e := f.Stat()
	if e != nil || !os.SameFile(st, actual) {
		return nil, ErrState
	}
	b, e := io.ReadAll(io.LimitReader(f, max+1))
	if e != nil || int64(len(b)) != st.Size() {
		return nil, ErrState
	}
	return b, nil
}

// Create only accepts a NEW updater directory. It never opens or adopts agent
// state, creates a MariaDB configuration, registers a service or contacts HTTPS.
func Create(ctx context.Context, root string, p Profile) (*Store, error) {
	return create(ctx, root, p, nativeVault())
}
func create(ctx context.Context, root string, p Profile, v vault) (*Store, error) {
	if !filepath.IsAbs(root) || filepath.Clean(root) != root || !p.Valid() || ctx.Err() != nil {
		return nil, ErrState
	}
	parents, e := privatefs.AcquireParents(root)
	if e != nil {
		return nil, ErrState
	}
	transfer := false
	defer func() {
		if !transfer {
			_ = parents.Close()
		}
	}()
	if privatefs.CreateSystem(root) != nil {
		return nil, ErrState
	}
	id, e := uuid.NewRandom()
	if e != nil {
		return nil, ErrState
	}
	public, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		return nil, ErrState
	}
	defer clear(key)
	plaintext := append([]byte(keyDomain), key...)
	defer clear(plaintext)
	sealed, e := v.seal(id, plaintext)
	if e != nil {
		return nil, ErrState
	}
	defer clear(sealed)
	cfg := configuration{1, id, p, base64.RawURLEncoding.EncodeToString(public), digest(sealed)}
	raw, e := json.Marshal(cfg)
	if e != nil {
		return nil, ErrState
	}
	if writeNew(filepath.Join(root, "bootstrap.json"), raw) != nil || writeNew(filepath.Join(root, "secrets.bin"), sealed) != nil || writeNew(filepath.Join(root, "lease.lock"), []byte(leaseMarker)) != nil {
		return nil, ErrState
	}
	f, e := privatefs.NewSystemFile(filepath.Join(root, "bootstrap.db"))
	if e != nil {
		return nil, ErrState
	}
	if f.Close() != nil {
		return nil, ErrState
	}
	s, e := connect(ctx, root, parents, v)
	if e != nil {
		return nil, e
	}
	transfer = true
	r := record{Status: Status{InstallationID: id, Identity: p.Identity, Phase: "initialized", Stage: AwaitingDatabase}}
	b, _ := json.Marshal(r)
	_, e = s.db.ExecContext(ctx, `CREATE TABLE state(id INTEGER PRIMARY KEY CHECK(id=1),body BLOB NOT NULL); CREATE TABLE events(seq INTEGER PRIMARY KEY AUTOINCREMENT,kind TEXT NOT NULL,stage TEXT NOT NULL,revision INTEGER NOT NULL); INSERT INTO state VALUES(1,?); INSERT INTO events(kind,stage,revision) VALUES('identity_created','awaiting_database',0);`, b)
	if e != nil {
		s.bad = true
		_ = s.Close()
		return nil, ErrState
	}
	return s, nil
}
func Open(ctx context.Context, root string) (*Store, error) { return open(ctx, root, nativeVault()) }
func open(ctx context.Context, root string, v vault) (*Store, error) {
	parents, e := privatefs.AcquireParents(root)
	if e != nil {
		return nil, ErrState
	}
	s, e := connect(ctx, root, parents, v)
	if e != nil {
		_ = parents.Close()
		return nil, e
	}
	if _, e = s.load(ctx); e != nil {
		_ = s.Close()
		return nil, e
	}
	return s, nil
}
func connect(ctx context.Context, root string, parents *privatefs.ParentLease, v vault) (*Store, error) {
	if !filepath.IsAbs(root) || filepath.Clean(root) != root || ctx.Err() != nil || privatefs.CheckSystem(root) != nil {
		return nil, ErrState
	}
	entries, e := os.ReadDir(root)
	if e != nil {
		return nil, ErrState
	}
	for _, entry := range entries {
		switch entry.Name() {
		case "bootstrap.json", "secrets.bin", "lease.lock", "bootstrap.db", "bootstrap.db-journal":
		default:
			return nil, ErrState
		}
		if entry.IsDir() || privatefs.CheckSystem(filepath.Join(root, entry.Name())) != nil {
			return nil, ErrState
		}
	}
	raw, e := readPrivate(filepath.Join(root, "bootstrap.json"), 4096)
	var cfg configuration
	if e != nil || decode(raw, &cfg, 4096) != nil || cfg.Schema != 1 || cfg.InstallationID == uuid.Nil || !cfg.Profile.Valid() {
		return nil, ErrState
	}
	public, e := base64.RawURLEncoding.Strict().DecodeString(cfg.PublicKey)
	if e != nil || len(public) != ed25519.PublicKeySize || len(cfg.SealedSHA256) != 64 {
		return nil, ErrState
	}
	sealed, e := readPrivate(filepath.Join(root, "secrets.bin"), custody.MaxCiphertext)
	if e != nil {
		return nil, ErrState
	}
	defer clear(sealed)
	if digest(sealed) != cfg.SealedSHA256 {
		return nil, ErrState
	}
	b, e := readPrivate(filepath.Join(root, "lease.lock"), 64)
	if e != nil || string(b) != leaseMarker {
		return nil, ErrState
	}
	if privatefs.CheckSystem(filepath.Join(root, "bootstrap.db")) != nil {
		return nil, ErrState
	}
	lease, e := os.OpenFile(filepath.Join(root, "lease.lock"), os.O_RDWR, 0)
	if e != nil {
		return nil, ErrState
	}
	if privatefs.Lock(lease) != nil {
		_ = lease.Close()
		return nil, ErrBusy
	}
	p := filepath.ToSlash(filepath.Join(root, "bootstrap.db"))
	if filepath.VolumeName(root) != "" {
		p = "/" + p
	}
	uri := (&url.URL{Scheme: "file", Path: p, RawQuery: "mode=rw"}).String()
	db, e := sql.Open("sqlite", uri)
	if e != nil {
		_ = lease.Close()
		return nil, ErrState
	}
	db.SetMaxOpenConns(1)
	s := &Store{root: root, config: cfg, configBytes: raw, db: db, lease: lease, parents: parents, vault: v}
	s.info, e = os.Stat(root)
	if e == nil {
		_, e = db.ExecContext(ctx, `PRAGMA busy_timeout=1000; PRAGMA synchronous=FULL; PRAGMA journal_mode=DELETE;`)
	}
	if e == nil {
		var check string
		e = db.QueryRowContext(ctx, `PRAGMA quick_check`).Scan(&check)
		if e == nil && check != "ok" {
			e = ErrState
		}
	}
	if e != nil {
		s.bad = true
		_ = s.Close()
		return nil, ErrState
	}
	return s, nil
}
func (s *Store) check() error {
	if s == nil || s.closed || s.bad {
		return ErrState
	}
	info, e := os.Stat(s.root)
	if e != nil || !os.SameFile(s.info, info) || privatefs.CheckSystem(s.root) != nil {
		return ErrState
	}
	b, e := readPrivate(filepath.Join(s.root, "bootstrap.json"), 4096)
	if e != nil || !bytes.Equal(b, s.configBytes) {
		return ErrState
	}
	return nil
}
func (s *Store) load(ctx context.Context) (record, error) {
	var r record
	if s.check() != nil || ctx.Err() != nil {
		return r, ErrState
	}
	var raw []byte
	if s.db.QueryRowContext(ctx, `SELECT body FROM state WHERE id=1`).Scan(&raw) != nil || decode(raw, &r, maxBootstrapRecord) != nil || !r.Status.valid() || !validEffects(r.NativeEffects) || !s.validPlans(r) || pendingEffect(r) && r.Status.Stage == Complete || r.Status.InstallationID != s.config.InstallationID || r.Status.Identity != s.config.Profile.Identity {
		return r, ErrState
	}
	if r.Status.FirstHeartbeatConfirmed != (r.LastReceipt != nil) || r.Status.FirstHeartbeatConfirmed != (r.FirstReceipt != nil) {
		return record{}, ErrState
	}
	for _, last := range []*Receipt{r.FirstReceipt, r.LastReceipt} {
		if last == nil {
			continue
		}
		hash, e := hex.DecodeString(last.HeartbeatSHA256)
		if e != nil || len(hash) != 32 || last.Protocol != "updater-heartbeat/v1" || last.Component != "updater" || last.ObservationID == uuid.Nil || last.InstallationID != r.Status.InstallationID || last.Identity != r.Status.Identity || last.Sequence < 1 || last.Sequence > r.Status.Sequence || last.ServerTime.IsZero() || last.ServerTime.Location() != time.UTC {
			return record{}, ErrState
		}
	}
	if r.FirstReceipt != nil && r.FirstReceipt.Sequence > r.LastReceipt.Sequence {
		return record{}, ErrState
	}
	if r.Pending == nil && r.Attempted || r.Pending != nil && (!r.Pending.Valid() || r.Pending.InstallationID != r.Status.InstallationID || r.Pending.Identity != r.Status.Identity || r.Pending.Sequence != r.Status.Sequence || r.Pending.Revision > r.Status.Revision || stageIndex(r.Pending.Stage) > stageIndex(r.Status.Stage)) {
		return record{}, ErrState
	}
	return r, nil
}

// save atomically commits state and its nonsecret installation event. A failed
// commit poisons this owner: no network/control effect is allowed afterwards.
func (s *Store) save(ctx context.Context, r record, event string) error {
	if s.check() != nil || !r.Status.valid() || !validEffects(r.NativeEffects) || !s.validPlans(r) || pendingEffect(r) && r.Status.Stage == Complete {
		return ErrState
	}
	if event != "" {
		var count int
		if s.db.QueryRowContext(ctx, `SELECT count(*) FROM events`).Scan(&count) != nil || count >= 4096 {
			return ErrState
		}
	}
	raw, e := json.Marshal(r)
	if e != nil || len(raw) > maxBootstrapRecord {
		return ErrState
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return ErrState
	}
	defer tx.Rollback()
	_, e = tx.ExecContext(ctx, `UPDATE state SET body=? WHERE id=1`, raw)
	if e == nil && event != "" {
		_, e = tx.ExecContext(ctx, `INSERT INTO events(kind,stage,revision) VALUES(?,?,?)`, event, string(r.Status.Stage), r.Status.Revision)
	}
	if e == nil {
		e = tx.Commit()
	}
	if e != nil {
		s.bad = true
		return ErrUncertain
	}
	return nil
}
func (s *Store) key() (ed25519.PrivateKey, error) {
	sealed, e := readPrivate(filepath.Join(s.root, "secrets.bin"), custody.MaxCiphertext)
	if e != nil {
		return nil, ErrState
	}
	defer clear(sealed)
	if digest(sealed) != s.config.SealedSHA256 {
		return nil, ErrState
	}
	plain, e := s.vault.open(s.config.InstallationID, sealed)
	if e != nil {
		return nil, ErrState
	}
	defer clear(plain)
	if len(plain) != len(keyDomain)+ed25519.PrivateKeySize || string(plain[:len(keyDomain)]) != keyDomain {
		return nil, ErrState
	}
	key := ed25519.PrivateKey(bytes.Clone(plain[len(keyDomain):]))
	derived := ed25519.NewKeyFromSeed(key[:32])
	defer clear(derived)
	if !bytes.Equal(derived, key) || base64.RawURLEncoding.EncodeToString(key.Public().(ed25519.PublicKey)) != s.config.PublicKey {
		clear(key)
		return nil, ErrState
	}
	return key, nil
}
func (s *Store) Status(ctx context.Context) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, e := s.load(ctx)
	return r.Status, e
}

type Inspection struct {
	Status
	PendingObservationID *uuid.UUID                   `json:"pending_observation_id"`
	PendingAttempted     bool                         `json:"pending_attempted"`
	LastReceipt          *Receipt                     `json:"last_receipt"`
	FirstReceipt         *Receipt                     `json:"first_receipt"`
	NativeEffects        []Effect                     `json:"native_effects,omitempty"`
	JourneyPlans         *JourneyPlans                `json:"journey_plans,omitempty"`
	Destination          *installprotocol.Destination `json:"destination,omitempty"`
}

func (s *Store) Inspect(ctx context.Context) (Inspection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, e := s.load(ctx)
	if e != nil {
		return Inspection{}, e
	}
	view := Inspection{Status: r.Status, PendingAttempted: r.Attempted, LastReceipt: r.LastReceipt, FirstReceipt: r.FirstReceipt, NativeEffects: r.NativeEffects, JourneyPlans: r.JourneyPlans}
	if s.config.Profile.Destination != nil {
		destination := *s.config.Profile.Destination
		view.Destination = &destination
	}
	if r.Pending != nil {
		id := r.Pending.ObservationID
		view.PendingObservationID = &id
	}
	return view, nil
}
func (s *Store) Profile() Profile {
	p := s.config.Profile
	if p.Destination != nil {
		d := *p.Destination
		p.Destination = &d
	}
	return p
}

// Advance records installer-confirmed facts only. It never grants update/SCM
// authority or verifies MariaDB/agent health on behalf of the installer.
func (s *Store) Advance(ctx context.Context, expected, next Stage) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, e := s.load(ctx)
	if e != nil {
		return Status{}, e
	}
	if pendingEffect(r) || !effectGatesAdvance(r, next) || !follows(expected, next) || r.Status.Phase != "paired" || !r.Status.FirstHeartbeatConfirmed || r.Status.Interrupted {
		return r.Status, ErrState
	}
	if r.Status.Stage == next {
		return r.Status, nil
	} // same already-confirmed transition
	if r.Status.Stage != expected {
		return r.Status, ErrState
	}
	r.Status.Stage = next
	r.Status.Revision++
	e = s.save(ctx, r, "stage_confirmed")
	return r.Status, e
}
func (s *Store) Interrupt(ctx context.Context, interrupted bool) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, e := s.load(ctx)
	if e != nil {
		return Status{}, e
	}
	if r.Status.Phase != "paired" || r.Status.Stage == Complete {
		return r.Status, ErrState
	}
	if r.Status.Interrupted == interrupted {
		return r.Status, nil
	}
	r.Status.Interrupted = interrupted
	r.Status.Revision++
	event := "resumed"
	if interrupted {
		event = "interrupted"
	}
	e = s.save(ctx, r, event)
	return r.Status, e
}
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return s.closeErr
	}
	s.closed = true
	if s.db.Close() != nil {
		s.closeErr = ErrState
		quarantined.Store(s, s)
		return s.closeErr
	}
	if s.lease.Close() != nil {
		s.closeErr = ErrState
		quarantined.Store(s, s)
		return s.closeErr
	}
	if s.parents.Close() != nil {
		s.closeErr = ErrState
	}
	return s.closeErr
}
