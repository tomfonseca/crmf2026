//go:build windows

package bootstrap

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/agent/managed"
	"github.com/crmf/crmf/internal/agent/source"
	"github.com/google/uuid"
)

func nativeAdoptionFixture(t *testing.T) (*Store, AgentPlan) {
	t.Helper()
	ctx := context.Background()
	s, e := Create(ctx, filepath.Join(t.TempDir(), "updater"), fixtureDestinationProfile())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = s.Close() })
	// Synthetic already-paired/receipted journal only; no real pair/code/central,
	// SCM install/start, ERP or existing installation is used by this fixture.
	r, e := s.load(ctx)
	if e != nil {
		t.Fatal(e)
	}
	r.Status.Phase = "paired"
	r.Status.FirstHeartbeatConfirmed = true
	r.Status.AcknowledgedStage = AwaitingDatabase
	r.Status.Sequence = 1
	for _, kind := range []EffectKind{InstallUpdater, StartUpdater} {
		r.NativeEffects = append(r.NativeEffects, Effect{ID: uuid.New(), Kind: kind, TargetSHA256: strings.Repeat("a", 64), Outcome: "confirmed", EvidenceSHA256: strings.Repeat("b", 64), DispatchVersion: 1, Attempted: true})
	}
	h := fixtureHeartbeat()
	h.InstallationID = r.Status.InstallationID
	receipt := fixtureReceipt(h)
	r.FirstReceipt = &receipt
	r.LastReceipt = &receipt
	if e = s.save(ctx, r, "synthetic_pair_and_receipt"); e != nil {
		t.Fatal(e)
	}
	device := s.config.Profile.DeviceID
	p := AgentPlan{Protocol: "agent-adoption/v1", InstallationID: s.config.InstallationID, AgentRoot: filepath.Join(t.TempDir(), "agent"), Profile: managed.Profile{ExpectedDeviceID: &device, ExpectedTenantID: s.config.Profile.TenantID, ExpectedStoreID: s.config.Profile.StoreID, Origin: s.config.Profile.Origin, IntervalSeconds: 5400, Source: source.Config{Host: "127.0.0.1", Port: 3306, Database: "gerente", User: "crmf_reader", SourceStore: 4, Timezone: "America/Sao_Paulo"}}}
	if !p.Valid() {
		t.Fatal("invalid public fixture plan")
	}
	return s, p
}
func TestNativeUpdaterToAgentOriginalIdentityHandoffAndLostResponse(t *testing.T) {
	ctx := context.Background()
	s, p := nativeAdoptionFixture(t)
	hash, _ := p.Digest()
	intent, e := s.BeginEffect(ctx, ProtectDatabase, hash)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.ObserveAgent(ctx, intent.ID, p); !errors.Is(e, ErrUncertain) {
		t.Fatal("unattempted adoption manufactured evidence")
	}
	before, _ := os.ReadFile(filepath.Join(s.root, "secrets.bin"))
	o, e := s.AdoptAgent(ctx, intent.ID, p, []byte("synthetic-handoff-password"))
	if e != nil || !o.OriginalIdentity || !o.ProtectedConfiguration || o.ActualAccountVerified || o.DatabaseVerified || o.AgentReady {
		t.Fatal("original protected identity not adopted", e)
	}
	if _, e = o.Digest(); e != nil {
		t.Fatal(e)
	}
	after, _ := os.ReadFile(filepath.Join(s.root, "secrets.bin"))
	if !bytes.Equal(before, after) {
		t.Fatal("source custody changed")
	}
	targetBefore, _ := os.ReadFile(filepath.Join(p.AgentRoot, "secrets.bin"))
	if bytes.Equal(before, targetBefore) {
		t.Fatal("ciphertext copied instead of resealed")
	}
	if _, e = s.AdoptAgent(ctx, intent.ID, p, []byte("replacement-password")); !errors.Is(e, ErrUncertain) {
		t.Fatal("same dispatch replayed", e)
	}
	targetAfter, _ := os.ReadFile(filepath.Join(p.AgentRoot, "secrets.bin"))
	if !bytes.Equal(targetBefore, targetAfter) {
		t.Fatal("target rewritten on repeated dispatch")
	}
	root := s.root
	if s.Close() != nil {
		t.Fatal("source close")
	}
	s, e = Open(ctx, root)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	// Simulate a response lost AFTER target commit; resume observes, never writes.
	observed, e := s.ObserveAgent(ctx, intent.ID, p)
	if e != nil || observed != o {
		t.Fatal("read-only reconciliation failed", e)
	}
	if _, e = s.ClaimEffect(ctx, intent.ID, hash); !errors.Is(e, ErrUncertain) {
		t.Fatal("reopen reset dispatch fence")
	}
	view, e := s.Inspect(ctx)
	if e != nil || view.Stage != AwaitingDatabase || view.NativeEffects[2].Outcome != "pending" {
		t.Fatal("adoption advanced/resolved automatically", e)
	}
	digest, _ := observed.Digest()
	if e = s.ResolveEffect(ctx, intent.ID, "confirmed", digest); e != nil {
		t.Fatal(e)
	}
}
func TestNativeAdoptionRefusesRetargetAndPreservesUncertainExistingRoot(t *testing.T) {
	ctx := context.Background()
	s, p := nativeAdoptionFixture(t)
	hash, _ := p.Digest()
	intent, e := s.BeginEffect(ctx, ProtectDatabase, hash)
	if e != nil {
		t.Fatal(e)
	}
	changed := p
	changed.AgentRoot += "-other"
	if _, e = s.AdoptAgent(ctx, intent.ID, changed, []byte("synthetic-password")); !errors.Is(e, ErrState) {
		t.Fatal("target changed", e)
	}
	view, _ := s.Inspect(ctx)
	if view.NativeEffects[2].Attempted {
		t.Fatal("invalid plan consumed dispatch")
	}
	if e = os.Mkdir(p.AgentRoot, 0700); e != nil {
		t.Fatal(e)
	}
	sentinel := filepath.Join(p.AgentRoot, "existing.fixture")
	if e = os.WriteFile(sentinel, []byte("preserve"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = s.AdoptAgent(ctx, intent.ID, p, []byte("synthetic-password")); !errors.Is(e, ErrUncertain) {
		t.Fatal("existing target adopted or cleared", e)
	}
	b, _ := os.ReadFile(sentinel)
	if string(b) != "preserve" {
		t.Fatal("existing resource changed")
	}
	if _, e = s.ObserveAgent(ctx, intent.ID, p); !errors.Is(e, ErrUncertain) {
		t.Fatal("partial/foreign target became absence proof")
	}
	if _, e = s.AdoptAgent(ctx, intent.ID, p, []byte("synthetic-password")); !errors.Is(e, ErrUncertain) {
		t.Fatal("uncertain dispatch retried")
	}
}
