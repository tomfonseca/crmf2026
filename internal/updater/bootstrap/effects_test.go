//go:build !windows

package bootstrap

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

var effectTarget = strings.Repeat("a", 64)
var effectEvidence = strings.Repeat("b", 64)

func confirmNative(t *testing.T, s *Store, k EffectKind) {
	t.Helper()
	x, e := s.BeginEffect(context.Background(), k, effectTarget)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.ResolveEffect(context.Background(), x.ID, "confirmed", effectEvidence); e != nil {
		t.Fatal(e)
	}
}
func observeNative(t *testing.T, s *Store) {
	t.Helper()
	r := &fakeReporter{publish: func(h Heartbeat) (Receipt, error) { return fixtureReceipt(h), nil }}
	if _, e := s.Report(context.Background(), "0.2.0", fixtureHeartbeat().Inventory, r); e != nil {
		t.Fatal(e)
	}
}
func TestNativeEffectIntentPersistsAndReopenNeverGrantsReplay(t *testing.T) {
	ctx := context.Background()
	s := fixtureStore(t)
	x, e := s.BeginEffect(ctx, InstallUpdater, effectTarget)
	if e != nil || x.ID == uuid.Nil || x.Outcome != "pending" {
		t.Fatal("intent failed", e)
	}
	root := s.root
	if s.Close() != nil {
		t.Fatal("close")
	}
	s, e = open(ctx, root, fixtureVault())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	view, e := s.Inspect(ctx)
	if e != nil || len(view.NativeEffects) != 1 || view.NativeEffects[0] != x {
		t.Fatal("intent not durable", e)
	}
	if _, e = s.BeginEffect(ctx, InstallUpdater, effectTarget); !errors.Is(e, ErrUncertain) {
		t.Fatal("pending native effect replay authorized", e)
	}
	if e = s.ResolveEffect(ctx, uuid.New(), "confirmed", effectEvidence); !errors.Is(e, ErrState) {
		t.Fatal("resolved another effect")
	}
	if e = s.ResolveEffect(ctx, x.ID, "confirmed", effectEvidence); e != nil {
		t.Fatal(e)
	}
	if e = s.ResolveEffect(ctx, x.ID, "confirmed", effectEvidence); e != nil {
		t.Fatal("same evidence not idempotent", e)
	}
	if e = s.ResolveEffect(ctx, x.ID, "not_applied", effectTarget); !errors.Is(e, ErrState) {
		t.Fatal("confirmed effect contradicted")
	}
	if _, e = s.BeginEffect(ctx, InstallUpdater, effectTarget); !errors.Is(e, ErrState) {
		t.Fatal("confirmed native effect repeated")
	}
}
func TestNativeAbsenceRequiresPositiveEvidenceBeforeFreshAttempt(t *testing.T) {
	ctx := context.Background()
	s := fixtureStore(t)
	x, e := s.BeginEffect(ctx, InstallUpdater, effectTarget)
	if e != nil {
		t.Fatal(e)
	}
	for _, outcome := range []string{"timeout", "failed", "", "not_received"} {
		if e = s.ResolveEffect(ctx, x.ID, outcome, effectEvidence); !errors.Is(e, ErrState) {
			t.Fatal("error treated as positive absence")
		}
	}
	if e = s.ResolveEffect(ctx, x.ID, "not_applied", ""); !errors.Is(e, ErrState) {
		t.Fatal("absence accepted without evidence")
	}
	if e = s.ResolveEffect(ctx, x.ID, "not_applied", effectEvidence); e != nil {
		t.Fatal(e)
	}
	if _, e = s.BeginEffect(ctx, InstallUpdater, effectEvidence); !errors.Is(e, ErrState) {
		t.Fatal("target replaced on retry")
	}
	next, e := s.BeginEffect(ctx, InstallUpdater, effectTarget)
	if e != nil || next.ID == x.ID {
		t.Fatal("not a distinct explicit attempt", e)
	}
	view, e := s.Inspect(ctx)
	if e != nil || len(view.NativeEffects) != 2 || view.NativeEffects[0].ID != x.ID || view.NativeEffects[0].Outcome != "not_applied" || view.NativeEffects[1].ID != next.ID {
		t.Fatal("prior attempt/evidence discarded", e)
	}
	if e = s.ResolveEffect(ctx, x.ID, "confirmed", effectEvidence); !errors.Is(e, ErrState) {
		t.Fatal("stale receipt completed a fresh attempt")
	}
}
func TestNativeEffectsGatePairStageAndCompletion(t *testing.T) {
	ctx := context.Background()
	s := fixtureStore(t)
	if _, e := s.BeginEffect(ctx, StartUpdater, effectTarget); !errors.Is(e, ErrState) {
		t.Fatal("updater start before install/pair")
	}
	pending, e := s.BeginEffect(ctx, InstallUpdater, effectTarget)
	if e != nil {
		t.Fatal(e)
	}
	f := &fakePair{}
	if _, e = s.pair(ctx, "ABCD2345", f); !errors.Is(e, ErrUncertain) || f.calls != 0 {
		t.Fatal("pair bypassed pending native intent")
	}
	if e = s.ResolveEffect(ctx, pending.ID, "confirmed", effectEvidence); e != nil {
		t.Fatal(e)
	}
	pairFixture(t, s)
	confirmNative(t, s, StartUpdater)
	observeNative(t, s)
	if _, e = s.Advance(ctx, AwaitingDatabase, DatabaseVerified); !errors.Is(e, ErrState) {
		t.Fatal("no actual DB protection confirmation")
	}
	confirmNative(t, s, ProtectDatabase)
	if _, e = s.Advance(ctx, AwaitingDatabase, DatabaseVerified); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Advance(ctx, DatabaseVerified, AgentRegistered); !errors.Is(e, ErrState) {
		t.Fatal("registration skipped")
	}
	confirmNative(t, s, RegisterAgent)
	if _, e = s.Advance(ctx, DatabaseVerified, AgentRegistered); e != nil {
		t.Fatal(e)
	}
	x, e := s.BeginEffect(ctx, StartAgent, effectTarget)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Interrupt(ctx, true); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Interrupt(ctx, false); e != nil {
		t.Fatal(e)
	}
	if _, e = s.BeginEffect(ctx, StartAgent, effectTarget); !errors.Is(e, ErrUncertain) {
		t.Fatal("resume replayed native start")
	}
	if _, e = s.Advance(ctx, AgentRegistered, Complete); !errors.Is(e, ErrState) {
		t.Fatal("pending Start yielded success")
	}
	if e = s.ResolveEffect(ctx, x.ID, "confirmed", effectEvidence); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Advance(ctx, AgentRegistered, Complete); e != nil {
		t.Fatal(e)
	}
}
func TestNativeCatalogRejectsCommandsAndInvalidEvidence(t *testing.T) {
	s := fixtureStore(t)
	ctx := context.Background()
	for _, k := range []EffectKind{"restart", "capture", "unlock_reader", "shell", "install_updater --password secret"} {
		if _, e := s.BeginEffect(ctx, k, effectTarget); !errors.Is(e, ErrState) {
			t.Fatal("arbitrary command accepted")
		}
	}
	for _, digest := range []string{"", strings.Repeat("A", 64), "secret", strings.Repeat("a", 63)} {
		if _, e := s.BeginEffect(ctx, InstallUpdater, digest); !errors.Is(e, ErrState) {
			t.Fatal("unbounded/noncanonical metadata accepted")
		}
	}
}
