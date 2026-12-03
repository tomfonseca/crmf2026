package setupelevation

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strconv"
	"strings"
	"sync"
)

const sessionFlag = "--elevated-session="

type session struct {
	pid   uint32
	nonce string
}

func parseSession(arg string) (session, error) {
	var s session
	if !strings.HasPrefix(arg, sessionFlag) {
		return s, ErrElevation
	}
	parts := strings.Split(strings.TrimPrefix(arg, sessionFlag), "-")
	if len(parts) != 2 || len(parts[1]) != 32 || strings.ToLower(parts[1]) != parts[1] {
		return s, ErrElevation
	}
	pid, err := strconv.ParseUint(parts[0], 10, 32)
	if err != nil || pid == 0 || strconv.FormatUint(pid, 10) != parts[0] {
		return s, ErrElevation
	}
	b, err := hex.DecodeString(parts[1])
	if err != nil || len(b) != 16 || string(b) == string(make([]byte, 16)) {
		return s, ErrElevation
	}
	return session{uint32(pid), parts[1]}, nil
}
func newSession(pid uint32) (session, error) {
	var b [16]byte
	if pid == 0 {
		return session{}, ErrElevation
	}
	if _, err := rand.Read(b[:]); err != nil {
		return session{}, ErrElevation
	}
	return session{pid, hex.EncodeToString(b[:])}, nil
}
func (s session) argument() string {
	return sessionFlag + strconv.FormatUint(uint64(s.pid), 10) + "-" + s.nonce
}
func (s session) pipeName() string {
	return `\\.\pipe\CRMF-Setup-Elevation-v1-` + strconv.FormatUint(uint64(s.pid), 10) + "-" + s.nonce
}

type custody interface{ close() error }
type admissionState struct {
	mu       sync.Mutex
	source   *Source
	native   custody
	closed   bool
	closeErr error
}

// Admission either permits this admitted elevated process, or observes the ONE
// original elevated process to completion. Public session text is not authority.
type Admission struct {
	*admissionState
	RunHere  bool
	ExitCode uint32
	Hold     bool
}

func Enter(ctx context.Context, args []string) (*Admission, error) {
	if ctx == nil || ctx.Err() != nil || len(args) > 1 {
		return nil, ErrElevation
	}
	var s session
	var err error
	if len(args) == 1 {
		s, err = parseSession(args[0])
		if err != nil {
			return nil, ErrElevation
		}
	}
	source, err := Acquire(ctx)
	if err != nil {
		return nil, ErrElevation
	}
	a := &Admission{admissionState: &admissionState{source: source}}
	err = nativeEnter(ctx, a, s)
	if err != nil && !a.Hold {
		if a.Close() != nil {
			a.Hold = true
		}
	}
	if a.Hold {
		uncertain.Store(a, a)
	}
	return a, err
}
func (a *Admission) Close() error {
	if a == nil || a.admissionState == nil {
		return ErrElevation
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return a.closeErr
	}
	if a.Hold {
		return ErrElevation
	}
	a.closed = true
	if a.native != nil && a.native.close() != nil {
		a.closeErr = ErrElevation
		a.Hold = true
		uncertain.Store(a, a)
		return a.closeErr
	}
	if a.source.Close() != nil {
		a.closeErr = ErrElevation
		a.Hold = true
		uncertain.Store(a, a)
	}
	return a.closeErr
}

// Preserve prevents a failed/unknown installed actor from losing pre-UAC source
// or native process/job custody. It does not terminate, retry or reset anything.
func (a *Admission) Preserve() {
	if a != nil {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.Hold = true
		uncertain.Store(a, a)
	}
}
