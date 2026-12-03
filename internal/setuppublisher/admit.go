// Package setuppublisher binds Windows Authenticode's VERIFIED primary signer
// to an exact, source-compiled publisher certificate pin. It is not operational
// authorization, protected ancestor custody, elevation or installed acceptance.
package setuppublisher

import (
	"context"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"sync"
)

var ErrPublisher = errors.New("setup publisher unconfirmed; preserve original artifacts; no fallback")

// Deliberately unconfigured. Only a reviewed source/release change may set the
// authorized public leaf certificate's DER SHA-256. Never load from argv, env,
// receipt, profile, adjacent file or an unverified certificate. No LAB substitute.
const publisherCertificateSHA256 = ""

type candidate interface {
	certificate(context.Context) ([32]byte, error)
	close() error
}
type opener func(string) (candidate, error)

type guardState struct {
	mu       sync.Mutex
	source   candidate
	closed   bool
	closeErr error
}

// Guard retains a read-only file handle denying write/delete. Copies share the
// same lifetime. It does NOT pin ancestors or make a path safe for UAC/handoff.
type Guard struct{ *guardState }

func (g *Guard) Close() error {
	if g == nil || g.guardState == nil {
		return ErrPublisher
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.closed {
		g.closed = true
		if g.source.close() != nil {
			g.closeErr = ErrPublisher
		}
	}
	return g.closeErr
}

// AdmitSelf takes its path from the OS, never from an operator/profile selector.
// The missing compiled pin rejects BEFORE even resolving/opening the executable.
func AdmitSelf(ctx context.Context) (*Guard, error) {
	if ctx == nil || ctx.Err() != nil {
		return nil, ErrPublisher
	}
	if _, err := parsePin(publisherCertificateSHA256); err != nil {
		return nil, ErrPublisher
	}
	path, err := os.Executable()
	if err != nil {
		return nil, ErrPublisher
	}
	return admit(ctx, path, publisherCertificateSHA256, nativeOpen)
}

// AdmitWorker is for the exact already-sealed worker under protected staging.
// Its certificate must match the SAME source-compiled distribution publisher.
func AdmitWorker(ctx context.Context, path string) (*Guard, error) {
	return admit(ctx, path, publisherCertificateSHA256, nativeOpen)
}

func parsePin(text string) ([32]byte, error) {
	var pin [32]byte
	if len(text) != 64 || strings.ToLower(text) != text {
		return pin, ErrPublisher
	}
	data, err := hex.DecodeString(text)
	if err != nil || len(data) != 32 {
		return pin, ErrPublisher
	}
	copy(pin[:], data)
	if pin == ([32]byte{}) {
		return [32]byte{}, ErrPublisher
	}
	return pin, nil
}

func admit(ctx context.Context, path, text string, open opener) (*Guard, error) {
	if ctx == nil || ctx.Err() != nil || open == nil {
		return nil, ErrPublisher
	}
	pin, err := parsePin(text)
	if err != nil {
		return nil, ErrPublisher
	}
	source, err := open(path)
	if err != nil || source == nil {
		if source != nil {
			_ = source.close()
		}
		return nil, ErrPublisher
	}
	matched := false
	defer func() {
		if !matched {
			_ = source.close()
		}
	}()
	actual, err := source.certificate(ctx)
	if err != nil || ctx.Err() != nil || subtle.ConstantTimeCompare(pin[:], actual[:]) != 1 {
		return nil, ErrPublisher
	}
	matched = true
	return &Guard{&guardState{source: source}}, nil
}
