// Package worklease serializes ALL installer-worker effects, including intervals
// where bootstrap leases must be released for database/network I/O. A positive
// lock acquisition, not missing service/root/PID, proves the prior holder can no
// longer execute an effect under this protocol. Never wrap a spawned writer and
// release early: caller holds until every original native call has quiesced.
package worklease

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/installer/journeywire"
	"github.com/google/uuid"
)

var ErrLease = errors.New("original installer actor unconfirmed; preserve journal and guards")

const marker = "CRMF/installer-actor/v1\n"

type Actor struct {
	Protocol   string                `json:"protocol"`
	ID         uuid.UUID             `json:"id"`
	Operation  journeywire.Operation `json:"operation"`
	CreatedUTC time.Time             `json:"created_utc"`
}
type Lease struct {
	mu                 sync.Mutex
	root               string
	file               *os.File
	parents            *privatefs.ParentLease
	id                 uuid.UUID
	begun, closed, bad bool
}

var quarantine sync.Map

// Create never adopts an existing namespace or modifies its ACL.
func Create(root string) (*Lease, error) {
	parents, e := privatefs.AcquireParents(root)
	if e != nil {
		return nil, ErrLease
	}
	ok := false
	defer func() {
		if !ok {
			_ = parents.Close()
		}
	}()
	if privatefs.CreateSystem(root) != nil {
		return nil, ErrLease
	}
	f, e := privatefs.NewSystemFile(filepath.Join(root, "actor.lock"))
	if e != nil {
		return nil, ErrLease
	}
	if privatefs.Lock(f) != nil {
		_ = f.Close()
		return nil, ErrLease
	}
	n, we := io.WriteString(f, marker)
	if we != nil || n != len(marker) || f.Sync() != nil {
		quarantine.Store(f, f)
		return nil, ErrLease
	}
	ok = true
	return &Lease{root: root, file: f, parents: parents}, nil
}

// Open makes no writes and refuses an incomplete/tampered namespace. It cannot
// return while the original actor still holds the exclusive native lock.
func Open(root string) (*Lease, error) {
	parents, e := privatefs.AcquireParents(root)
	if e != nil {
		return nil, ErrLease
	}
	ok := false
	defer func() {
		if !ok {
			_ = parents.Close()
		}
	}()
	if privatefs.CheckSystem(root) != nil || privatefs.CheckSystem(filepath.Join(root, "actor.lock")) != nil {
		return nil, ErrLease
	}
	entries, e := os.ReadDir(root)
	if e != nil || len(entries) > 257 {
		return nil, ErrLease
	}
	for _, p := range entries {
		n := p.Name()
		if p.IsDir() || p.Type()&os.ModeSymlink != 0 {
			return nil, ErrLease
		}
		if n == "actor.lock" || n == "package.sha256" {
			continue
		}
		kind := strings.TrimPrefix(n, "actor-")
		if kind == n {
			kind = strings.TrimPrefix(n, "finished-")
		}
		if kind == n || !strings.HasSuffix(kind, ".json") {
			return nil, ErrLease
		}
		id, e := uuid.Parse(strings.TrimSuffix(kind, ".json"))
		if e != nil || id == uuid.Nil || id.String()+".json" != kind {
			return nil, ErrLease
		}
	}
	f, e := os.OpenFile(filepath.Join(root, "actor.lock"), os.O_RDWR, 0600)
	if e != nil {
		return nil, ErrLease
	}
	if privatefs.Lock(f) != nil {
		_ = f.Close()
		return nil, ErrLease
	}
	b := make([]byte, len(marker)+1)
	n, e := f.ReadAt(b, 0)
	if e != io.EOF || n != len(marker) || string(b[:n]) != marker {
		_ = f.Close()
		return nil, ErrLease
	}
	ok = true
	return &Lease{root: root, file: f, parents: parents}, nil
}

// Begin flushes a public one-shot intent before dispatch. No secret, package
// path, argv, PID, machine username, arbitrary error or output is recorded.
// BindPackage fixes the ORIGINAL public package/config digest at namespace birth.
// A later release cannot silently retarget an interrupted installation.
func (l *Lease) BindPackage(digest string, create bool) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.bad || len(digest) != 64 || strings.ToLower(digest) != digest {
		return ErrLease
	}
	if _, e := hex.DecodeString(digest); e != nil {
		return ErrLease
	}
	path := filepath.Join(l.root, "package.sha256")
	if create {
		f, e := privatefs.NewSystemFile(path)
		if e != nil {
			return ErrLease
		}
		n, we := f.WriteString(digest)
		se := f.Sync()
		ce := f.Close()
		if we != nil || n != 64 || se != nil || ce != nil {
			l.bad = true
			return ErrLease
		}
		return nil
	}
	if privatefs.CheckSystem(path) != nil {
		return ErrLease
	}
	f, e := os.Open(path)
	if e != nil {
		return ErrLease
	}
	b, e := io.ReadAll(io.LimitReader(f, 65))
	ce := f.Close()
	if e != nil || ce != nil || string(b) != digest {
		return ErrLease
	}
	return nil
}
func (l *Lease) Begin(op journeywire.Operation) (uuid.UUID, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.bad || l.begun || !op.Valid() {
		return uuid.Nil, ErrLease
	}
	entries, e := os.ReadDir(l.root)
	if e != nil || len(entries) > 255 {
		return uuid.Nil, ErrLease
	}
	id, e := uuid.NewRandom()
	if e != nil {
		return uuid.Nil, ErrLease
	}
	l.begun = true
	l.id = id
	e = l.save("actor-"+id.String()+".json", Actor{"installer-actor/v1", id, op, time.Now().UTC()})
	if e != nil {
		l.bad = true
		return uuid.Nil, ErrLease
	}
	return id, nil
}
func (l *Lease) save(name string, v any) error {
	b, e := json.Marshal(v)
	if e != nil || len(b) > 1024 {
		return ErrLease
	}
	f, e := privatefs.NewSystemFile(filepath.Join(l.root, name))
	if e != nil {
		return ErrLease
	}
	n, we := f.Write(b)
	se := f.Sync()
	ce := f.Close()
	if we != nil || n != len(b) || se != nil || ce != nil {
		return ErrLease
	}
	return nil
}

// Finish is a report of executor quiescence, NOT installation readiness. It
// never erases an intent or permits replay. Caller may close afterwards.
func (l *Lease) Finish() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.bad || !l.begun {
		return ErrLease
	}
	if e := l.save("finished-"+l.id.String()+".json", struct {
		Protocol          string    `json:"protocol"`
		ID                uuid.UUID `json:"id"`
		ExecutorQuiescent bool      `json:"executor_quiescent"`
	}{"installer-actor-result/v1", l.id, true}); e != nil {
		l.bad = true
		return ErrLease
	}
	return nil
}
func (l *Lease) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		if l.bad {
			return ErrLease
		}
		return nil
	}
	// Close must not be called on an executor still active. No goroutine/timer
	// here can decide that; ownership remains with the synchronous dispatcher.
	l.closed = true
	if l.file.Close() != nil {
		l.bad = true
		quarantine.Store(l, l)
		return ErrLease
	}
	if l.parents.Close() != nil {
		l.bad = true
		quarantine.Store(l, l)
		return ErrLease
	}
	if l.bad {
		return ErrLease
	}
	return nil
}
