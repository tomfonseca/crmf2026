//go:build windows

package managed

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/crmf/crmf/internal/agent/source"
)

func TestSourceClockRequiresOriginalLiveProofBeforeSourceCallback(t *testing.T) {
	ctx := context.Background()
	unpaired, _ := newStore(t)
	if got, e := unpaired.sourceClock(ctx, nil, func(context.Context, source.Config, []byte) (source.ClockObservation, error) {
		t.Fatal("unpaired source I/O")
		return source.ClockObservation{}, nil
	}); e != ErrState || got != (source.ClockObservation{}) {
		t.Fatal("unpaired clock accepted")
	}
	store, session, peer := sessionFixture(t)
	original := map[string][]byte{}
	for _, name := range []string{"config.json", "secrets.bin", "state.db"} {
		b, e := os.ReadFile(filepath.Join(store.root, name))
		if e != nil {
			t.Fatal(e)
		}
		original[name] = b
	}
	called := 0
	_, e := store.sourceClock(ctx, session.roots, func(_ context.Context, c source.Config, password []byte) (source.ClockObservation, error) {
		called++
		peer.mu.Lock()
		proofs := peer.auth
		peer.mu.Unlock()
		if proofs != 1 || c != store.config.Source || string(password) != "synthetic-original-password" {
			t.Fatal("source before original key proof or wrong protected credential")
		}
		return source.ClockObservation{}, source.ErrClock
	})
	if e != ErrState || called != 1 {
		t.Fatal("probe error exposed partial state", e)
	}
	for name, before := range original {
		after, e := os.ReadFile(filepath.Join(store.root, name))
		if e != nil || !bytes.Equal(before, after) {
			t.Fatal("clock probe changed original state/ciphertext")
		}
	}
}
