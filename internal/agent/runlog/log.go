// Package runlog owns bounded, private operational JSONL logs. Logs are not
// journals, authentication evidence, ERP receipts or permission to retry effects.
package runlog

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/crmf/crmf/internal/agent/privatefs"
)

const (
	RetentionDays       = 14
	MaxTotalBytes int64 = 50_000_000        // per installation, across the two services
	MaxBytes      int64 = MaxTotalBytes / 2 // fixed independent budgets; no shared writer
	marker              = "CRMF/operational-log/v1\n"
)

var (
	ErrLog   = errors.New("operational log unavailable; preserve existing files")
	ErrFull  = errors.New("operational log capacity exhausted")
	ErrClock = errors.New("operational log clock regressed or unavailable")
)

type Authority uint8

const (
	Agent Authority = iota + 1
	System
)

type Event uint8

const (
	Starting Event = iota + 1
	Ready
	CycleStarted
	CycleOK
	CycleFailed
	CycleCanceled
	Stopping
	Stopped
	StartupFailed
	ShutdownFailed
	ApplyStarted
	ApplyConfirmed
	HealthFailed
	RollbackStarted
	RollbackConfirmed
	HeartbeatStarted
	HeartbeatOK
	HeartbeatFailed
	ColdStateFailed
	ColdSpoolFailed
	ColdReadFailed
	ColdSendFailed
	ColdReadSendFailed
	ColdDayHot
	ColdChecksumMismatch
)

func eventName(e Event) (string, string) {
	switch e {
	case Starting:
		return "starting", "INFO"
	case Ready:
		return "ready", "INFO"
	case CycleStarted:
		return "cycle_started", "INFO"
	case CycleOK:
		return "cycle_ok", "INFO"
	case CycleFailed:
		return "cycle_failed", "ERROR"
	case CycleCanceled:
		return "cycle_canceled", "INFO"
	case Stopping:
		return "stopping", "INFO"
	case Stopped:
		return "stopped", "INFO"
	case StartupFailed:
		return "startup_failed", "ERROR"
	case ShutdownFailed:
		return "shutdown_failed", "ERROR"
	case ApplyStarted:
		return "apply_started", "INFO"
	case ApplyConfirmed:
		return "apply_confirmed", "INFO"
	case HealthFailed:
		return "health_failed", "ERROR"
	case RollbackStarted:
		return "rollback_started", "WARN"
	case RollbackConfirmed:
		return "rollback_confirmed", "INFO"
	case HeartbeatStarted:
		return "heartbeat_started", "INFO"
	case HeartbeatOK:
		return "heartbeat_ok", "INFO"
	case HeartbeatFailed:
		return "heartbeat_failed", "ERROR"
	case ColdStateFailed:
		return "cold_failed_state", "ERROR"
	case ColdSpoolFailed:
		return "cold_failed_spool", "ERROR"
	case ColdReadFailed:
		return "cold_failed_read", "ERROR"
	case ColdSendFailed:
		return "cold_failed_send", "ERROR"
	case ColdReadSendFailed:
		return "cold_failed_read_or_send", "ERROR"
	case ColdDayHot:
		return "cold_failed_day_still_hot", "WARN"
	case ColdChecksumMismatch:
		return "cold_failed_checksum_mismatch", "ERROR"
	default:
		return "", ""
	}
}

// Sidecar avoids changing strict managed-state/journal v1 inventories. Inserting
// logs inside those roots would make a previous schema-1 agent refuse rollback.
// The final nested layout needs an explicit compatible layout migration.
func Sidecar(state string) string { return filepath.Clean(state) + ".logs" }

type Log struct {
	mu               sync.Mutex
	root             string
	info             os.FileInfo
	lease            *os.File
	leaseInfo        os.FileInfo
	check            func(string) error
	newFile          func(string) (*os.File, error)
	component        string
	cycleStarted     time.Time
	now              func() time.Time
	maximum          int64
	closed, poisoned bool
}

// Open may create ONLY a new log directory. Existing partial/missing markers,
// unsafe ACLs, foreign files or incomplete lines are preserved and refused.
// An entirely removed log directory is non-authoritative and may be recreated;
// this never recreates state/configuration/keys or relaxes their inventories.
func Open(root string, authority Authority) (*Log, error) {
	if !filepath.IsAbs(root) || root != filepath.Clean(root) {
		return nil, ErrLog
	}
	l := &Log{root: root, now: time.Now, maximum: MaxBytes}
	create := privatefs.Create
	switch authority {
	case Agent:
		l.check = privatefs.Check
		l.newFile = privatefs.NewFile
		l.component = "agent"
	case System:
		create = privatefs.CreateSystem
		l.check = privatefs.CheckSystem
		l.newFile = privatefs.NewSystemFile
		l.component = "updater"
	default:
		return nil, ErrLog
	}
	if _, e := os.Lstat(root); os.IsNotExist(e) {
		if e := create(root); e != nil {
			return nil, privatefs.Diagnose("log_abrir", ErrLog, e)
		}
		f, e := l.newFile(filepath.Join(root, "lease.lock"))
		if e != nil {
			return nil, privatefs.Diagnose("log_abrir", ErrLog, e)
		}
		n, we := f.WriteString(marker)
		se := f.Sync()
		ce := f.Close()
		if we != nil || n != len(marker) || se != nil || ce != nil {
			return nil, ErrLog
		}
	}
	if e := l.check(root); e != nil {
		return nil, privatefs.Diagnose("log_abrir", ErrLog, e)
	}
	info, e := os.Lstat(root)
	if e != nil || !info.IsDir() {
		return nil, ErrLog
	}
	l.info = info
	lease, e := os.OpenFile(filepath.Join(root, "lease.lock"), os.O_RDWR, 0600)
	if e != nil {
		return nil, privatefs.Diagnose("log_abrir", ErrLog, e)
	}
	l.lease = lease
	l.leaseInfo, e = lease.Stat()
	if e != nil || privatefs.Lock(lease) != nil || !l.ready() {
		_ = lease.Close()
		return nil, ErrLog
	}
	if _, _, e = l.scan(); e != nil {
		_ = lease.Close()
		return nil, ErrLog
	}
	return l, nil
}
func (l *Log) ready() bool {
	if l == nil || l.closed || l.poisoned || l.lease == nil || !singleLink(l.lease) || l.check(l.root) != nil {
		return false
	}
	st, e := os.Lstat(l.root)
	if e != nil || !os.SameFile(st, l.info) {
		return false
	}
	path := filepath.Join(l.root, "lease.lock")
	if l.check(path) != nil {
		return false
	}
	st, e = os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() || !os.SameFile(st, l.leaseInfo) || st.Size() != int64(len(marker)) {
		return false
	}
	b := make([]byte, len(marker))
	n, e := l.lease.ReadAt(b, 0)
	return e == nil && n == len(marker) && string(b) == marker
}

type entry struct {
	name string
	day  time.Time
	info os.FileInfo
}

func (l *Log) scan() ([]entry, int64, error) {
	dir, e := os.Open(l.root)
	if e != nil {
		return nil, 0, ErrLog
	}
	entries, re := dir.ReadDir(RetentionDays + 2)
	ce := dir.Close()
	if re != nil && re != io.EOF || ce != nil || len(entries) > RetentionDays+1 {
		return nil, 0, ErrLog
	}
	found := false
	var files []entry
	var total int64
	for _, item := range entries {
		if item.Name() == "lease.lock" {
			found = true
			continue
		}
		name := item.Name()
		if len(name) != len("2006-01-02.jsonl") {
			return nil, 0, ErrLog
		}
		day, e := time.Parse("2006-01-02.jsonl", name)
		if e != nil || day.Format("2006-01-02.jsonl") != name {
			return nil, 0, ErrLog
		}
		path := filepath.Join(l.root, name)
		st, e := os.Lstat(path)
		if e != nil || !st.Mode().IsRegular() || l.check(path) != nil || st.Size() > l.maximum-total {
			return nil, 0, ErrLog
		}
		f, e := os.Open(path)
		if e != nil {
			return nil, 0, ErrLog
		}
		fi, se := f.Stat()
		var tail [1]byte
		if se == nil && st.Size() > 0 {
			_, se = f.ReadAt(tail[:], st.Size()-1)
			if tail[0] != '\n' {
				se = ErrLog
			}
		}
		oneLink := singleLink(f)
		ce := f.Close()
		if se != nil || ce != nil || !os.SameFile(st, fi) || !oneLink {
			return nil, 0, ErrLog
		}
		total += st.Size()
		files = append(files, entry{name, day, st})
	}
	if !found {
		return nil, 0, ErrLog
	}
	sort.Slice(files, func(i, j int) bool { return files[i].name < files[j].name })
	return files, total, nil
}

// Write accepts only closed event codes, never arbitrary text, errors, versions,
// URLs, identities, SQL, passwords, tokens or payloads. The OS UTC clock labels
// operational logs only; it NEVER selects ERP dates or authorizes operations.
// One owner, complete append + Sync; no truncation/repair after a partial write.
func (l *Log) Write(event Event) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	name, level := eventName(event)
	if name == "" || !l.ready() {
		return ErrLog
	}
	now := l.now().UTC()
	if now.IsZero() || now.Year() < 1 || now.Year() > 9999 {
		return ErrClock
	}
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	files, total, e := l.scan()
	if e != nil {
		l.poisoned = true
		return ErrLog
	}
	if len(files) > 0 && day.Before(files[len(files)-1].day) {
		return ErrClock
	}
	var duration *int64
	if event == CycleStarted {
		l.cycleStarted = now
	}
	if (event == CycleOK || event == CycleFailed || event == CycleCanceled) && !l.cycleStarted.IsZero() {
		ms := max(int64(0), now.Sub(l.cycleStarted).Milliseconds())
		duration = &ms
	}
	b, e := json.Marshal(struct {
		DurationMS *int64 `json:"duration_ms,omitempty"`
		Time       string `json:"time"`
		Level      string `json:"level"`
		Component  string `json:"component"`
		Event      string `json:"event"`
	}{duration, now.Format(time.RFC3339Nano), level, l.component, name})
	if e != nil || len(b) > 255 {
		return ErrLog
	}
	b = append(b, '\n')
	cutoff := day.AddDate(0, 0, -(RetentionDays - 1))
	filename := day.Format("2006-01-02.jsonl")
	// Inspect the entire bounded inventory BEFORE removing any dated log. Never
	// delete unknown files, the lease, the active day or any authoritative state.
	for _, file := range files {
		if file.name == filename {
			continue
		}
		if !file.day.Before(cutoff) && total+int64(len(b)) <= l.maximum {
			continue
		}
		path := filepath.Join(l.root, file.name)
		st, se := os.Lstat(path)
		if se != nil || !os.SameFile(st, file.info) || l.check(path) != nil || os.Remove(path) != nil {
			l.poisoned = true
			return ErrLog
		}
		total -= file.info.Size()
	}
	if total+int64(len(b)) > l.maximum {
		return ErrFull
	}
	path := filepath.Join(l.root, filename)
	var f *os.File
	st, se := os.Lstat(path)
	if os.IsNotExist(se) {
		f, e = l.newFile(path)
	} else if se != nil || !st.Mode().IsRegular() || l.check(path) != nil {
		e = ErrLog
	} else {
		f, e = os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0600)
		if e == nil {
			fi, fe := f.Stat()
			if fe != nil || !os.SameFile(st, fi) || !singleLink(f) {
				_ = f.Close()
				f = nil
				e = ErrLog
			}
		}
	}
	if e != nil {
		l.poisoned = true
		return privatefs.Diagnose("log_abrir", ErrLog, e)
	}
	if !singleLink(f) {
		_ = f.Close()
		l.poisoned = true
		return ErrLog
	}
	n, we := io.Copy(f, bytes.NewReader(b))
	se = f.Sync()
	ce := f.Close()
	if we != nil || n != int64(len(b)) || se != nil || ce != nil {
		l.poisoned = true
		return ErrLog
	}
	return nil
}
func (l *Log) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		if l.poisoned {
			return ErrLog
		}
		return nil
	}
	l.closed = true
	if l.lease != nil && l.lease.Close() != nil {
		l.poisoned = true
	}
	if l.poisoned {
		return ErrLog
	}
	return nil
}
