package setupelevation

import (
	"bytes"
	"context"
	"testing"
)

func publicFacts() facts { f := facts{Volume: 1, Index: 2}; f.SHA256[0] = 3; return f }
func TestClosedPublicProtocol(t *testing.T) {
	f := publicFacts()
	encoded := f.encode()
	actual, err := decodeFacts(encoded)
	if err != nil || !actual.matches(f) {
		t.Fatal("canonical facts")
	}
	bad := [][]byte{nil, encoded[:51], append(bytes.Clone(encoded), 0), make([]byte, 52)}
	for _, b := range bad {
		if _, err := decodeFacts(b); err != ErrElevation {
			t.Fatal("partial/extra facts accepted")
		}
	}
	if (facts{}).matches(f) || f.matches(facts{}) {
		t.Fatal("zero facts accepted")
	}
	mutated := f
	mutated.Index++
	if f.matches(mutated) {
		t.Fatal("retargeted identity")
	}
	s, err := newSession(123)
	if err != nil {
		t.Fatal(err)
	}
	roundtrip, err := parseSession(s.argument())
	if err != nil || roundtrip != s {
		t.Fatal("session")
	}
	for _, arg := range []string{"", "--elevate", "--force", sessionFlag + "0123-" + s.nonce, sessionFlag + "0-" + s.nonce, sessionFlag + "4294967296-" + s.nonce, sessionFlag + "123-00000000000000000000000000000000", s.argument() + "-extra"} {
		if _, err := parseSession(arg); err != ErrElevation {
			t.Fatal("selector/malformed session", arg)
		}
	}
}
func TestPublicEntryEmptyPublisherBeforeElevation(t *testing.T) {
	for _, args := range [][]string{nil, {"--force"}, {sessionFlag + "1-0123456789abcdef0123456789abcdef"}} {
		a, err := Enter(context.Background(), args)
		if a != nil || err != ErrElevation {
			t.Fatal("unconfigured publisher admitted before UAC/filesystem")
		}
	}
}

type fakeSource struct {
	f             facts
	err, closeErr error
	closes        int
}

func (f *fakeSource) facts() (facts, error) { return f.f, f.err }
func (f *fakeSource) close() error          { f.closes++; return f.closeErr }
func TestSourceAndAdmissionUnknownCloseSticky(t *testing.T) {
	file := &fakeSource{f: publicFacts(), closeErr: ErrElevation}
	s := &Source{&sourceState{file: file, original: file.f}}
	if s.recheck() != nil {
		t.Fatal("fixture")
	}
	copy := *s
	if s.Close() != ErrElevation || copy.Close() != ErrElevation || file.closes != 1 || s.recheck() != ErrElevation {
		t.Fatal("close retry/erasure")
	}
	file = &fakeSource{f: publicFacts()}
	s = &Source{&sourceState{file: file, original: file.f}}
	a := &Admission{admissionState: &admissionState{source: s}}
	a.Preserve()
	if a.Close() != ErrElevation || file.closes != 0 {
		t.Fatal("uncertain original release")
	}
}
