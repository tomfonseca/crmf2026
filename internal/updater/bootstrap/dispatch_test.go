//go:build !windows

package bootstrap

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestDispatchClaimSurvivesReopenAndNeverAuthorizesReplay(t *testing.T) {
	ctx := context.Background()
	s := fixtureStore(t)
	intent, e := s.BeginEffect(ctx, InstallUpdater, effectTarget)
	if e != nil {
		t.Fatal(e)
	}
	if intent.DispatchVersion != 1 || intent.Attempted {
		t.Fatal("new intent lacks explicit dispatch protocol")
	}
	if _, e = s.ClaimEffect(ctx, uuid.New(), effectTarget); !errors.Is(e, ErrState) {
		t.Fatal("foreign attempt claimed")
	}
	if _, e = s.ClaimEffect(ctx, intent.ID, effectEvidence); !errors.Is(e, ErrState) {
		t.Fatal("foreign target claimed")
	}
	first, e := s.ClaimEffect(ctx, intent.ID, effectTarget)
	if e != nil || !first.Attempted {
		t.Fatal("dispatch not consumed", e)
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
	if _, e = s.ClaimEffect(ctx, intent.ID, effectTarget); !errors.Is(e, ErrUncertain) {
		t.Fatal("crash/reopen replayed dispatch")
	}
	view, e := s.Inspect(ctx)
	if e != nil || !view.NativeEffects[0].Attempted || view.NativeEffects[0].ID != intent.ID || view.NativeEffects[0].Outcome != "pending" {
		t.Fatal("original pending attempt lost", e)
	}
	if _, e = s.Interrupt(ctx, true); !errors.Is(e, ErrState) {
		t.Fatal("unpaired fixture acquired paired interruption semantics")
	}
}
func TestPairedResumeDoesNotResetOriginalDispatchFence(t *testing.T) {
	ctx := context.Background()
	s := fixtureStore(t)
	installed, e := s.BeginEffect(ctx, InstallUpdater, effectTarget)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.ResolveEffect(ctx, installed.ID, "confirmed", effectEvidence); e != nil {
		t.Fatal(e)
	}
	// Synthetic paired journal fixture only; not an enrollment/SCM acceptance.
	r, e := s.load(ctx)
	if e != nil {
		t.Fatal(e)
	}
	r.Status.Phase = "paired"
	if e = s.save(ctx, r, "paired_dispatch_fixture"); e != nil {
		t.Fatal(e)
	}
	intent, e := s.BeginEffect(ctx, StartUpdater, effectTarget)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.ClaimEffect(ctx, intent.ID, effectTarget); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Interrupt(ctx, true); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Interrupt(ctx, false); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ClaimEffect(ctx, intent.ID, effectTarget); !errors.Is(e, ErrUncertain) {
		t.Fatal("resume reset one-shot fence")
	}
}
func TestLegacyPendingIntentCannotAcquireNewDispatchPermission(t *testing.T) {
	ctx := context.Background()
	s := fixtureStore(t)
	intent, e := s.BeginEffect(ctx, InstallUpdater, effectTarget)
	if e != nil {
		t.Fatal(e)
	}
	r, e := s.load(ctx)
	if e != nil {
		t.Fatal(e)
	}
	r.NativeEffects[0].DispatchVersion = 0
	if e = s.save(ctx, r, "legacy_fixture"); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ClaimEffect(ctx, intent.ID, effectTarget); !errors.Is(e, ErrUncertain) {
		t.Fatal("unfenced historical intent gained replay authority")
	}
}
