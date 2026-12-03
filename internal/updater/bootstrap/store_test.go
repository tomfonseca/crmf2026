//go:build !windows

package bootstrap

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/crmf/crmf/internal/shared/apiclient/ingestcontract"
	"github.com/google/uuid"
)

// Portable journal tests use an INTERNAL fixture vault. Public constructors
// always use native DPAPI; there is no runtime flag/fallback to this fixture.
func fixtureVault() vault {
	clone := func(_ uuid.UUID, b []byte) ([]byte, error) { return bytes.Clone(b), nil }
	return vault{seal: clone, open: clone}
}
func fixtureStore(t *testing.T) *Store {
	t.Helper()
	s, e := create(context.Background(), filepath.Join(t.TempDir(), "updater"), fixtureProfile(), fixtureVault())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

type fakePair struct {
	calls  int
	effect func() (*ingestcontract.PairDeviceResponse, error)
}

func (f *fakePair) PairDeviceWithResponse(context.Context, ingestcontract.DevicePairInput, ...ingestcontract.RequestEditorFn) (*ingestcontract.PairDeviceResponse, error) {
	f.calls++
	return f.effect()
}
func (*fakePair) ChallengePairStateWithResponse(context.Context, ingestcontract.PairStateChallengeInput, ...ingestcontract.RequestEditorFn) (*ingestcontract.ChallengePairStateResponse, error) {
	return nil, ErrUncertain
}
func (*fakePair) ConfirmPairStateWithResponse(context.Context, ingestcontract.PairStateConfirmInput, ...ingestcontract.RequestEditorFn) (*ingestcontract.ConfirmPairStateResponse, error) {
	return nil, ErrUncertain
}
func pairFixture(t *testing.T, s *Store) {
	t.Helper()
	f := &fakePair{effect: func() (*ingestcontract.PairDeviceResponse, error) {
		var raw []byte
		_ = s.db.QueryRow(`SELECT body FROM state WHERE id=1`).Scan(&raw)
		var r record
		if decode(raw, &r, 16384) != nil || r.Status.Phase != "pair_attempted" {
			t.Fatal("effect preceded durable intent")
		}
		b, _ := json.Marshal(s.config.Profile.Identity)
		return ingestcontract.ParsePairDeviceResponse(&http.Response{StatusCode: 201, Header: http.Header{"Content-Type": []string{"application/json"}, "Cache-Control": []string{"no-store"}}, Body: io.NopCloser(bytes.NewReader(b))})
	}}
	if _, e := s.pair(context.Background(), "ABCD2345", f); e != nil || f.calls != 1 {
		t.Fatalf("pair fixture: %v", e)
	}
}

type fakeReporter struct {
	publishes, lookups int
	publish, lookup    func(Heartbeat) (Receipt, error)
}

func (f *fakeReporter) Publish(_ context.Context, _ ed25519.PrivateKey, h Heartbeat) (Receipt, error) {
	f.publishes++
	return f.publish(h)
}
func (f *fakeReporter) Lookup(_ context.Context, _ ed25519.PrivateKey, h Heartbeat) (Receipt, error) {
	f.lookups++
	return f.lookup(h)
}
func TestPairTimeoutConsumesAttemptAndPreservesOriginalKey(t *testing.T) {
	s := fixtureStore(t)
	ctx := context.Background()
	sealed, _ := os.ReadFile(filepath.Join(s.root, "secrets.bin"))
	f := &fakePair{effect: func() (*ingestcontract.PairDeviceResponse, error) { return nil, errors.New("fixture timeout") }}
	if _, e := s.pair(ctx, "ABCD2345", f); !errors.Is(e, ErrUncertain) {
		t.Fatal(e)
	}
	if _, e := s.pair(ctx, "EFGH6789", f); !errors.Is(e, ErrUncertain) || f.calls != 1 {
		t.Fatal("pair replayed")
	}
	if _, e := s.recoverPair(ctx, f); !errors.Is(e, ErrUncertain) || f.calls != 1 {
		t.Fatal("negative recovery re-enrolled")
	}
	root := s.root
	if s.Close() != nil {
		t.Fatal("close")
	}
	reopened, e := open(ctx, root, fixtureVault())
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	status, e := reopened.Status(ctx)
	if e != nil || status.Phase != "pair_attempted" {
		t.Fatal("intent not durable")
	}
	after, _ := os.ReadFile(filepath.Join(root, "secrets.bin"))
	if !bytes.Equal(after, sealed) {
		t.Fatal("original key/ciphertext replaced")
	}
}
func TestLostHeartbeatIsLookedUpNotReplayedAcrossReopen(t *testing.T) {
	s := fixtureStore(t)
	pairFixture(t, s)
	ctx := context.Background()
	var original Heartbeat
	reporter := &fakeReporter{publish: func(h Heartbeat) (Receipt, error) {
		original = h
		var raw []byte
		_ = s.db.QueryRow(`SELECT body FROM state WHERE id=1`).Scan(&raw)
		var r record
		if decode(raw, &r, 16384) != nil || !r.Attempted || r.Pending == nil || r.Pending.ObservationID != h.ObservationID {
			t.Fatal("POST before intent")
		}
		return Receipt{}, ErrUncertain
	}, lookup: func(h Heartbeat) (Receipt, error) {
		if h.ObservationID != original.ObservationID || h.Digest() != original.Digest() {
			t.Fatal("original observation changed")
		}
		return fixtureReceipt(h), nil
	}}
	if _, e := s.Report(ctx, "0.1.7", fixtureHeartbeat().Inventory, reporter); !errors.Is(e, ErrUncertain) {
		t.Fatal(e)
	}
	if _, e := s.Advance(ctx, AwaitingDatabase, DatabaseVerified); e == nil {
		t.Fatal("advanced without central receipt")
	}
	root := s.root
	if s.Close() != nil {
		t.Fatal("close")
	}
	s, e := open(ctx, root, fixtureVault())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	status, e := s.Report(ctx, "0.1.8", fixtureHeartbeat().Inventory, reporter)
	if e != nil || !status.FirstHeartbeatConfirmed || reporter.publishes != 1 || reporter.lookups != 1 {
		t.Fatalf("write replay/false acknowledgment: %v", e)
	}
	reporter.publish = func(h Heartbeat) (Receipt, error) {
		if h.ObservationID == original.ObservationID || h.Sequence != original.Sequence+1 || h.UpdaterVersion != "0.1.8" {
			t.Fatal("not a distinct observation")
		}
		return fixtureReceipt(h), nil
	}
	if _, e = s.Report(ctx, "0.1.8", fixtureHeartbeat().Inventory, reporter); e != nil {
		t.Fatal(e)
	}
	view, e := s.Inspect(ctx)
	if e != nil || view.FirstReceipt == nil || view.LastReceipt == nil || view.FirstReceipt.ObservationID != original.ObservationID || view.FirstReceipt.ObservationID == view.LastReceipt.ObservationID {
		t.Fatal("first receipt not preserved separately from latest receipt")
	}
	if _, e = s.Advance(ctx, AwaitingDatabase, DatabaseVerified); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Interrupt(ctx, true); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Advance(ctx, DatabaseVerified, AgentRegistered); e == nil {
		t.Fatal("advanced interrupted installation")
	}
	if _, e = s.Interrupt(ctx, false); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Advance(ctx, DatabaseVerified, AgentRegistered); e != nil {
		t.Fatal(e)
	}
}
func TestExclusiveOwnershipAndNoExistingDirectoryAdoption(t *testing.T) {
	s := fixtureStore(t)
	ctx := context.Background()
	if second, e := open(ctx, s.root, fixtureVault()); !errors.Is(e, ErrBusy) {
		if second != nil {
			_ = second.Close()
		}
		t.Fatalf("duplicate owner: %v", e)
	}
	root := t.TempDir()
	path := filepath.Join(root, "original-agent-marker")
	if os.WriteFile(path, []byte("preserve"), 0600) != nil {
		t.Fatal("fixture")
	}
	if _, e := create(ctx, root, fixtureProfile(), fixtureVault()); e == nil {
		t.Fatal("adopted existing directory")
	}
	if _, e := open(ctx, root, fixtureVault()); e == nil {
		t.Fatal("opened non-bootstrap state")
	}
	b, e := os.ReadFile(path)
	if e != nil || string(b) != "preserve" {
		t.Fatal("modified existing state")
	}
}
