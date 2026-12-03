package setuppublisher

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
	"testing"
)

type fakeCandidate struct {
	hash     [32]byte
	failure  error
	closes   int
	closeErr error
	cancel   context.CancelFunc
}

func (s *fakeCandidate) certificate(context.Context) ([32]byte, error) {
	if s.cancel != nil {
		s.cancel()
	}
	return s.hash, s.failure
}
func (s *fakeCandidate) close() error { s.closes++; return s.closeErr }
func fixture() (*fakeCandidate, string) {
	hash := sha256.Sum256([]byte("public synthetic certificate bytes, not a real signer"))
	return &fakeCandidate{hash: hash}, hex.EncodeToString(hash[:])
}

func TestUnconfiguredPublicAdmissionRejectsWithoutAuthority(t *testing.T) {
	if publisherCertificateSHA256 != "" {
		t.Fatal("production publisher must not be invented by LAB tests")
	}
	if g, err := AdmitSelf(context.Background()); err == nil || g != nil {
		t.Fatal("unconfigured self accepted")
	}
	if g, err := AdmitWorker(context.Background(), "relative-or-nonexistent.exe"); err == nil || g != nil {
		t.Fatal("unconfigured worker accepted")
	}
}
func TestInvalidPolicyBeforeOpen(t *testing.T) {
	for _, pin := range []string{"", strings.Repeat("0", 64), strings.Repeat("A", 64), strings.Repeat("g", 64), strings.Repeat("a", 63), strings.Repeat("a", 65), " " + strings.Repeat("a", 64)} {
		called := false
		g, err := admit(context.Background(), "synthetic", pin, func(string) (candidate, error) { called = true; return nil, nil })
		if err == nil || g != nil || called {
			t.Fatal("invalid pin had side effects")
		}
	}
}
func TestCancelledAdmissionBeforeOpen(t *testing.T) {
	_, pin := fixture()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, ctx := range []context.Context{nil, ctx} {
		called := false
		g, err := admit(ctx, "synthetic", pin, func(string) (candidate, error) { called = true; return nil, nil })
		if err == nil || g != nil || called {
			t.Fatal("cancelled request opened files")
		}
	}
}
func TestFailureDiscardsAllAuthorityAndCloses(t *testing.T) {
	for _, mode := range []string{"open", "nil", "signature", "other-publisher", "cancelled-after-signature"} {
		t.Run(mode, func(t *testing.T) {
			source, pin := fixture()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			switch mode {
			case "signature":
				source.failure = ErrPublisher
			case "other-publisher":
				source.hash[0] ^= 1
			case "cancelled-after-signature":
				source.cancel = cancel
			}
			g, err := admit(ctx, "synthetic", pin, func(string) (candidate, error) {
				if mode == "open" {
					return source, ErrPublisher
				}
				if mode == "nil" {
					return nil, nil
				}
				return source, nil
			})
			if err == nil || g != nil || mode != "nil" && source.closes != 1 {
				t.Fatal("partial trust or resources leaked")
			}
		})
	}
}
func TestGuardCopyAndConcurrentClose(t *testing.T) {
	source, pin := fixture()
	g, err := admit(context.Background(), "synthetic", pin, func(string) (candidate, error) { return source, nil })
	if err != nil || source.closes != 0 {
		t.Fatal("successful guard not retained")
	}
	copied := *g
	var group sync.WaitGroup
	for i := 0; i < 32; i++ {
		group.Go(func() {
			if copied.Close() != nil {
				t.Error("close")
			}
		})
	}
	group.Wait()
	if g.Close() != nil || source.closes != 1 {
		t.Fatal("guard copied its lifetime")
	}
}
func TestCloseErrorIsSticky(t *testing.T) {
	source, pin := fixture()
	source.closeErr = ErrPublisher
	g, err := admit(context.Background(), "synthetic", pin, func(string) (candidate, error) { return source, nil })
	if err != nil || g.Close() != ErrPublisher || g.Close() != ErrPublisher || source.closes != 1 {
		t.Fatal("close failure lost")
	}
	var zero Guard
	if zero.Close() != ErrPublisher {
		t.Fatal("zero guard accepted")
	}
}
func FuzzCanonicalPin(f *testing.F) {
	_, valid := fixture()
	f.Add(valid)
	f.Add("")
	f.Add(strings.Repeat("0", 64))
	f.Fuzz(func(t *testing.T, text string) {
		pin, err := parsePin(text)
		if err == nil && (len(text) != 64 || text != hex.EncodeToString(pin[:]) || pin == ([32]byte{})) {
			t.Fatal("noncanonical authority")
		}
	})
}
