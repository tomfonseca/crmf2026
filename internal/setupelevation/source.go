// Package setupelevation owns original distribution custody across UAC. Public
// facts are comparison data, NEVER authority to skip source publisher admission.
package setupelevation

import (
	"context"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"sync"

	"github.com/crmf/crmf/internal/setuppublisher"
)

var ErrElevation = errors.New("original elevation custody unconfirmed; preserve original process and package")
var uncertain sync.Map

type facts struct {
	Volume uint32
	Index  uint64
	SHA256 [32]byte
}

func (f facts) valid() bool { return f.Volume != 0 && f.Index != 0 && f.SHA256 != [32]byte{} }
func (f facts) encode() []byte {
	b := make([]byte, 52)
	copy(b, "CRMFUAC1")
	binary.BigEndian.PutUint32(b[8:], f.Volume)
	binary.BigEndian.PutUint64(b[12:], f.Index)
	copy(b[20:], f.SHA256[:])
	return b
}
func decodeFacts(b []byte) (facts, error) {
	var f facts
	if len(b) != 52 || string(b[:8]) != "CRMFUAC1" {
		return f, ErrElevation
	}
	f.Volume = binary.BigEndian.Uint32(b[8:])
	f.Index = binary.BigEndian.Uint64(b[12:])
	copy(f.SHA256[:], b[20:])
	if !f.valid() {
		return facts{}, ErrElevation
	}
	return f, nil
}
func (f facts) matches(other facts) bool {
	return f.valid() && other.valid() && subtle.ConstantTimeCompare(f.encode(), other.encode()) == 1
}

type sourceFile interface {
	facts() (facts, error)
	close() error
}
type sourceState struct {
	mu        sync.Mutex
	file      sourceFile
	publisher *setuppublisher.Guard
	closed    bool
	closeErr  error
	path      string
	original  facts
}

// Source retains exact original file plus ancestry. Copies share close state.
// No path is accepted from command line, environment, receipt or caller.
type Source struct{ *sourceState }

func Acquire(ctx context.Context) (*Source, error) {
	publisher, err := setuppublisher.AdmitSelf(ctx)
	if err != nil {
		return nil, ErrElevation
	}
	path, file, err := openSelf()
	if err != nil {
		if publisher.Close() != nil {
			uncertain.Store(publisher, publisher)
		}
		return nil, ErrElevation
	}
	f, err := file.facts()
	if err != nil || !f.valid() || ctx.Err() != nil {
		s := &Source{&sourceState{file: file, publisher: publisher, path: path}}
		if s.Close() != nil {
			uncertain.Store(s, s)
		}
		return nil, ErrElevation
	}
	return &Source{&sourceState{file: file, publisher: publisher, path: path, original: f}}, nil
}
func (s *Source) recheck() error {
	if s == nil || s.sourceState == nil {
		return ErrElevation
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrElevation
	}
	f, err := s.file.facts()
	if err != nil || !s.original.matches(f) {
		return ErrElevation
	}
	return nil
}
func (s *Source) Close() error {
	if s == nil || s.sourceState == nil {
		return ErrElevation
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return s.closeErr
	}
	s.closed = true
	// Keep publisher and ALL original resources if release is uncertain.
	if s.file.close() != nil {
		s.closeErr = ErrElevation
		uncertain.Store(s, s)
		return s.closeErr
	}
	if s.publisher != nil && s.publisher.Close() != nil {
		s.closeErr = ErrElevation
		uncertain.Store(s, s)
	}
	return s.closeErr
}
