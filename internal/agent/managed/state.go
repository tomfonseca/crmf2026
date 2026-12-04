// Package managed owns protected installation state and original device identity.
package managed

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sync"

	"github.com/crmf/crmf/internal/agent/custody"
	"github.com/crmf/crmf/internal/agent/history"
	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

var ErrState = errors.New("protected agent state unconfirmed; preserve original configuration, secrets and spool; no reset or automatic retry")

type Profile struct {
	ExpectedDeviceID *uuid.UUID    `json:"expected_device_id,omitempty"`
	ExpectedTenantID uuid.UUID     `json:"expected_tenant_id"`
	ExpectedStoreID  uuid.UUID     `json:"expected_store_id"`
	Origin           string        `json:"origin"`
	Source           source.Config `json:"source"`
	IntervalSeconds  int           `json:"interval_seconds"`
}
type Config struct {
	Version        int       `json:"schema_version"`
	InstallationID uuid.UUID `json:"installation_id"`
	Profile
}
type Status struct {
	InstallationID uuid.UUID            `json:"installation_id"`
	Phase          string               `json:"phase"`
	Identity       rawprotocol.Identity `json:"identity"`
	RawOnly        bool                 `json:"raw_only"`
	SyncBlocked    string               `json:"sync_blocked,omitempty"`
}
type Store struct {
	erpGate           history.Gate
	historySummary    *agentcontrol.SyncHistory
	historyInitial    bool
	lastConfig        agentcontrol.Config
	syncBlocked       string
	tokenMu           sync.Mutex
	accessCache       cachedAccess
	cycleMu           sync.Mutex
	mu                sync.Mutex
	root              string
	config            Config
	configBytes       []byte
	rootInfo          os.FileInfo
	lease             *os.File
	parents           *privatefs.ParentLease
	db                *sql.DB
	uncertain, closed bool
	closeErr          error
}

// Prevent os.File finalizers releasing uncertain native leases before process exit.
var quarantined sync.Map

func exact(raw []byte, names ...string) bool {
	d := json.NewDecoder(bytes.NewReader(raw))
	t, e := d.Token()
	if e != nil || t != json.Delim('{') {
		return false
	}
	seen := map[string]bool{}
	for d.More() {
		t, e = d.Token()
		name, ok := t.(string)
		if e != nil || !ok || seen[name] {
			return false
		}
		found := false
		for _, allowed := range names {
			if allowed == name {
				found = true
			}
		}
		if !found {
			return false
		}
		seen[name] = true
		var v json.RawMessage
		if d.Decode(&v) != nil || bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return false
		}
	}
	t, e = d.Token()
	if e != nil || t != json.Delim('}') || len(seen) != len(names) {
		return false
	}
	_, e = d.Token()
	return e == io.EOF
}

// Existing installations retain their exact original format/ciphertext. Only
// new setup profiles opt into an additional local device-identity assertion.
func exactInstallation(raw []byte, names ...string) bool {
	if exact(raw, names...) {
		return true
	}
	return exact(raw, append(names, "expected_device_id")...)
}
func validProfile(p Profile) bool {
	if p.ExpectedDeviceID != nil && *p.ExpectedDeviceID == uuid.Nil || p.ExpectedTenantID == uuid.Nil || p.ExpectedStoreID == uuid.Nil || p.Source.Validate() != nil || p.IntervalSeconds < 10 || p.IntervalSeconds > 86400 {
		return false
	}
	c, e := deviceclient.New(deviceclient.Config{Origin: p.Origin})
	if e != nil {
		return false
	}
	c.Close()
	return true
}
func ReadProfile(input io.Reader) (Profile, error) {
	var zero Profile
	b, e := io.ReadAll(io.LimitReader(input, 4097))
	if e != nil || len(b) > 4096 || !exactInstallation(b, "origin", "source", "interval_seconds", "expected_tenant_id", "expected_store_id") {
		return zero, ErrState
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(b, &fields)
	if _, e = source.ReadConfig(bytes.NewReader(fields["source"])); e != nil {
		return zero, ErrState
	}
	var p Profile
	if json.Unmarshal(b, &p) != nil || !validProfile(p) {
		return zero, ErrState
	}
	return p, nil
}
func writeNew(path string, b []byte) error {
	f, e := privatefs.NewFile(path)
	if e != nil {
		return ErrState
	}
	_, we := f.Write(b)
	se := f.Sync()
	ce := f.Close()
	if we != nil || se != nil || ce != nil || privatefs.Check(path) != nil {
		return ErrState
	}
	return nil
}
func readPrivate(path string, max int64) ([]byte, error) {
	if privatefs.Check(path) != nil {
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
	actual, e := f.Stat()
	if e != nil || !os.SameFile(st, actual) {
		_ = f.Close()
		return nil, ErrState
	}
	b, e := io.ReadAll(io.LimitReader(f, max+1))
	ce := f.Close()
	if e != nil || ce != nil || int64(len(b)) != st.Size() {
		return nil, ErrState
	}
	return b, nil
}
func database(root string) (*sql.DB, error) {
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(root, "state.db"))}
	if filepath.VolumeName(root) != "" {
		u.Path = "/" + u.Path
	}
	q := u.Query()
	q.Set("mode", "rw")
	q.Add("_pragma", "busy_timeout(1000)")
	q.Add("_pragma", "synchronous(FULL)")
	u.RawQuery = q.Encode()
	db, e := sql.Open("sqlite", u.String())
	if e != nil {
		return nil, ErrState
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

// Create never adopts an existing path. Any partial initialization is preserved.
// Password/key are DPAPI sealed BEFORE any network call. No plaintext secrets in files.
func Create(ctx context.Context, root string, p Profile, password []byte) (*Store, error) {
	return createInstallation(ctx, root, p, password, nil)
}

func createInstallation(ctx context.Context, root string, p Profile, password []byte, adopted *adoptedIdentity) (result *Store, err error) {
	step := "state_profile"
	defer func() {
		if err != nil {
			err = setupFailure(step)
		}
	}()
	if !validProfile(p) || len(password) < 1 || len(password) > 1024 || bytes.IndexByte(password, 0) >= 0 {
		return nil, ErrState
	}
	step = "state_destination"
	root, e := filepath.Abs(root)
	if e != nil {
		return nil, ErrState
	}
	if _, e = os.Lstat(root); !os.IsNotExist(e) {
		return nil, ErrState
	}
	step = "state_parents"
	parents, e := privatefs.AcquireParents(root)
	if e != nil {
		return nil, ErrState
	}
	releaseParents := true
	defer func() {
		if releaseParents && parents.Close() != nil {
			if result != nil {
				_ = result.Close()
				result = nil
			}
			step, err = "state_parent_close", ErrState
		}
	}()
	step = "state_create"
	if privatefs.Create(root) != nil {
		return nil, ErrState
	}
	step = "state_key"
	var id uuid.UUID
	if adopted != nil {
		id = adopted.installation
	} else {
		id, e = uuid.NewRandom()
		if e != nil {
			return nil, ErrState
		}
	}
	cfg := Config{Version: 1, InstallationID: id, Profile: p}
	configData, _ := json.Marshal(cfg)
	seed := make([]byte, ed25519.SeedSize)
	defer clear(seed)
	if adopted != nil {
		copy(seed, adopted.key[:ed25519.SeedSize])
	} else if _, e = rand.Read(seed); e != nil {
		return nil, ErrState
	}
	digest := sha256.Sum256(configData)
	plain := make([]byte, 67+len(password))
	defer clear(plain)
	plain[0] = 1
	copy(plain[1:33], seed)
	copy(plain[33:65], digest[:])
	binary.BigEndian.PutUint16(plain[65:67], uint16(len(password)))
	copy(plain[67:], password)
	step = "state_seal"
	encrypted, e := custody.Seal(id, plain)
	if e != nil {
		return nil, ErrState
	}
	step = "state_persist"
	for _, file := range []struct {
		name string
		b    []byte
	}{{"config.json", configData}, {"secrets.bin", encrypted}, {"lease.lock", []byte("CRMF/managed/v1\n")}, {"state.db", nil}} {
		if writeNew(filepath.Join(root, file.name), file.b) != nil {
			return nil, ErrState
		}
	}
	step = "state_spool"
	local, e := spool.Create(ctx, filepath.Join(root, "spool"), p.Source.SourceStore)
	if e != nil {
		// The constructor may have quarantined a partially opened SQLite
		// store. Retain its namespace pins until process exit as well.
		releaseParents = false
		quarantined.Store(parents, true)
		return nil, ErrState
	}
	if local.Close() != nil {
		releaseParents = false
		quarantined.Store(parents, true)
		return nil, ErrState
	}
	step = "state_database"
	db, e := database(root)
	if e != nil {
		return nil, ErrState
	}
	phase, binding := "initialized", ""
	if adopted != nil {
		phase = "paired"
		b, _ := json.Marshal(adopted.identity)
		binding = string(b)
	}
	_, e = db.ExecContext(ctx, `PRAGMA journal_mode=DELETE; CREATE TABLE installation(singleton INTEGER PRIMARY KEY CHECK(singleton=1),version INTEGER NOT NULL CHECK(version=1),phase TEXT NOT NULL CHECK(phase IN ('initialized','pair_attempted','paired')),binding TEXT NOT NULL); INSERT INTO installation VALUES(1,1,?,?);`, phase, binding)
	ce := db.Close()
	if ce != nil {
		releaseParents = false
		quarantined.Store(parents, true)
	}
	if e != nil || ce != nil {
		return nil, ErrState
	}
	step = "state_verify"
	return Open(ctx, root)
}
func Open(ctx context.Context, root string) (*Store, error) {
	root, e := filepath.Abs(root)
	if e != nil {
		return nil, ErrState
	}
	parents, e := privatefs.AcquireParents(root)
	if e != nil {
		return nil, ErrState
	}
	s := &Store{root: root, parents: parents}
	ok := false
	defer func() {
		if !ok {
			_ = s.Close()
		}
	}()
	if privatefs.Check(root) != nil {
		return nil, ErrState
	}
	st, e := os.Lstat(root)
	if e != nil || !st.IsDir() {
		return nil, ErrState
	}
	s.rootInfo = st
	lease, e := os.OpenFile(filepath.Join(root, "lease.lock"), os.O_RDWR, 0600)
	if e != nil {
		return nil, ErrState
	}
	s.lease = lease
	if privatefs.Check(lease.Name()) != nil || privatefs.Lock(lease) != nil {
		return nil, ErrState
	}
	marker := make([]byte, len("CRMF/managed/v1\n"))
	n, e := lease.ReadAt(marker, 0)
	info, se := lease.Stat()
	if e != nil || se != nil || n != len(marker) || info.Size() != int64(len(marker)) || string(marker) != "CRMF/managed/v1\n" {
		return nil, ErrState
	}
	raw, e := readPrivate(filepath.Join(root, "config.json"), 4096)
	if e != nil || !exactInstallation(raw, "schema_version", "installation_id", "origin", "source", "interval_seconds", "expected_tenant_id", "expected_store_id") {
		return nil, ErrState
	}
	if json.Unmarshal(raw, &s.config) != nil || s.config.Version != 1 || s.config.InstallationID == uuid.Nil {
		return nil, ErrState
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	if _, e = source.ReadConfig(bytes.NewReader(fields["source"])); e != nil || !validProfile(s.config.Profile) {
		return nil, ErrState
	}
	s.configBytes = raw
	entries, e := os.ReadDir(root)
	if e != nil {
		return nil, ErrState
	}
	for _, entry := range entries {
		switch entry.Name() {
		case "config.json", "secrets.bin", "lease.lock", "state.db", "state.db-journal", "spool", "cycle":
		default:
			return nil, ErrState
		}
		if privatefs.Check(filepath.Join(root, entry.Name())) != nil {
			return nil, ErrState
		}
	}
	dbInfo, e := os.Lstat(filepath.Join(root, "state.db"))
	if e != nil || !dbInfo.Mode().IsRegular() || dbInfo.Size() > 1024*1024 || privatefs.Check(filepath.Join(root, "state.db")) != nil {
		return nil, ErrState
	}
	s.db, e = database(root)
	if e != nil {
		return nil, ErrState
	}
	var integrity, journal string
	if s.db.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&integrity) != nil || integrity != "ok" || s.db.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journal) != nil || journal != "delete" {
		return nil, ErrState
	}
	if _, e = s.status(ctx); e != nil {
		return nil, ErrState
	}
	key, pw, e := s.secrets()
	clear(key)
	clear(pw)
	if e != nil {
		return nil, ErrState
	}
	local, e := spool.Open(ctx, filepath.Join(root, "spool"), s.config.Source.SourceStore)
	if e != nil {
		s.uncertain = true
		return nil, ErrState
	}
	if local.Close() != nil {
		quarantined.Store(local, true)
		s.uncertain = true
		return nil, ErrState
	}
	ok = true
	return s, nil
}
func (s *Store) secrets() (ed25519.PrivateKey, []byte, error) {
	b, e := readPrivate(filepath.Join(s.root, "secrets.bin"), custody.MaxCiphertext)
	if e != nil {
		return nil, nil, ErrState
	}
	p, e := custody.Open(s.config.InstallationID, b)
	if e != nil {
		return nil, nil, ErrState
	}
	defer clear(p)
	hash := sha256.Sum256(s.configBytes)
	if len(p) < 68 || len(p) > 1091 || bytes.IndexByte(p[67:], 0) >= 0 || p[0] != 1 || !bytes.Equal(p[33:65], hash[:]) || int(binary.BigEndian.Uint16(p[65:67])) != len(p)-67 {
		return nil, nil, ErrState
	}
	return ed25519.NewKeyFromSeed(p[1:33]), bytes.Clone(p[67:]), nil
}
func (s *Store) status(ctx context.Context) (Status, error) {
	var zero Status
	var version, count int
	var phase, binding string
	if s.closed || s.uncertain || ctx.Err() != nil || privatefs.Check(s.root) != nil {
		return zero, ErrState
	}
	st, e := os.Lstat(s.root)
	if e != nil || !os.SameFile(st, s.rootInfo) {
		return zero, ErrState
	}
	if s.db.QueryRowContext(ctx, "SELECT count(*) FROM installation").Scan(&count) != nil || count != 1 || s.db.QueryRowContext(ctx, "SELECT version,phase,binding FROM installation WHERE singleton=1").Scan(&version, &phase, &binding) != nil || version != 1 {
		return zero, ErrState
	}
	result := Status{InstallationID: s.config.InstallationID, Phase: phase, RawOnly: true, SyncBlocked: s.syncBlocked}
	switch phase {
	case "initialized", "pair_attempted":
		if binding != "" {
			return zero, ErrState
		}
	case "paired":
		if json.Unmarshal([]byte(binding), &result.Identity) != nil || !s.matchesIdentity(result.Identity) {
			return zero, ErrState
		}
	default:
		return zero, ErrState
	}
	return result, nil
}
func (s *Store) Status(ctx context.Context) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	result, e := s.status(ctx)
	if e != nil {
		return result, e
	}
	local, e := spool.Open(ctx, filepath.Join(s.root, "spool"), s.config.Source.SourceStore)
	if e != nil {
		result.SyncBlocked = "spool_unavailable_or_limit"
		return result, nil
	}
	records, e := local.InlineTransfers(ctx)
	if e != nil {
		result.SyncBlocked = "spool_inspection_required"
	} else {
		for _, r := range records {
			if r.InlineState == "inspection" {
				result.SyncBlocked = "inline_inspection"
				break
			}
		}
	}
	if local.Close() != nil {
		quarantined.Store(local, true)
		s.uncertain = true
		return Status{}, ErrState
	}
	return result, nil
}
func (s *Store) Config() Config { return s.config }
func (s *Store) phase(ctx context.Context, from, to string, identity rawprotocol.Identity) error {
	s.invalidateAccess()
	binding := ""
	if to == "paired" {
		if !s.matchesIdentity(identity) {
			return ErrState
		}
		b, _ := json.Marshal(identity)
		binding = string(b)
	}
	s.uncertain = true
	result, e := s.db.ExecContext(ctx, "UPDATE installation SET phase=?,binding=? WHERE singleton=1 AND phase=?", to, binding, from)
	if e != nil {
		return ErrState
	}
	n, e := result.RowsAffected()
	if e != nil || n != 1 || ctx.Err() != nil {
		return ErrState
	}
	s.uncertain = false
	return nil
}
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.invalidateAccess()
	if s.closed {
		return s.closeErr
	}
	s.closed = true
	if s.db != nil && s.db.Close() != nil {
		s.closeErr = ErrState
		quarantined.Store(s, true)
		return s.closeErr
	}
	if s.lease != nil && s.lease.Close() != nil {
		s.closeErr = ErrState
		quarantined.Store(s, true)
		return s.closeErr
	}
	// A quarantined child spool may still own native I/O even after this
	// store's database and file lease closed. Do not release its ancestry.
	if s.uncertain {
		s.closeErr = ErrState
		quarantined.Store(s, true)
		return s.closeErr
	}
	if s.parents.Close() != nil {
		s.closeErr = ErrState
		quarantined.Store(s, true)
		return s.closeErr
	}
	return nil
}
