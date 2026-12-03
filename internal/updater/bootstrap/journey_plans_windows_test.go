//go:build windows

package bootstrap

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/agent/managed"
	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/installer/serviceproof"
	"github.com/google/uuid"
)

func TestDurableJourneyPlansOriginalTargetsSurviveReopen(t *testing.T) {
	// Only journal/DPAPI in nonce-owned roots; no SCM, ERP or central invocation.
	ctx := context.Background()
	root := filepath.Join(t.TempDir(), "plan-bound-updater")
	s, e := Create(ctx, root, fixtureDestinationProfile())
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = s.Close() }()
	updater := serviceproof.Plan{Service: serviceproof.Updater, Executable: `C:\Program Files\CRMF\updater.exe`, StateRoot: root, ExecutableSHA256: strings.Repeat("a", 64)}
	if e = s.BindUpdaterPlan(ctx, updater); e != nil {
		t.Fatal(e)
	}
	first, e := s.Inspect(ctx)
	if e != nil || first.JourneyPlans == nil {
		t.Fatal("missing durable updater plan", e)
	}
	if e = s.BindUpdaterPlan(ctx, updater); e != nil {
		t.Fatal(e)
	}
	same, _ := s.Inspect(ctx)
	if same.Revision != first.Revision {
		t.Fatal("idempotence mutated revision")
	}
	wrong := updater
	wrong.ExecutableSHA256 = strings.Repeat("c", 64)
	if e = s.BindUpdaterPlan(ctx, wrong); !errors.Is(e, ErrState) {
		t.Fatal("updater retarget allowed")
	}
	wrongHash, _ := wrong.Digest()
	if _, e = s.BeginEffect(ctx, InstallUpdater, wrongHash); !errors.Is(e, ErrState) {
		t.Fatal("intent escaped original updater plan")
	}
	updaterHash, _ := updater.Digest()
	// Simulate prior installation+pairing+receipt assertions in a journal fixture;
	// never claim these metadata assertions are native acceptance.
	r, e := s.load(ctx)
	if e != nil {
		t.Fatal(e)
	}
	r.Status.Phase = "paired"
	r.Status.Sequence = 1
	r.Status.FirstHeartbeatConfirmed = true
	r.Status.AcknowledgedStage = AwaitingDatabase
	for _, kind := range []EffectKind{InstallUpdater, StartUpdater} {
		r.NativeEffects = append(r.NativeEffects, Effect{ID: uuid.New(), Kind: kind, TargetSHA256: updaterHash, Outcome: "confirmed", EvidenceSHA256: strings.Repeat("b", 64), DispatchVersion: 1, Attempted: true})
	}
	h := fixtureHeartbeat()
	h.InstallationID = r.Status.InstallationID
	receipt := fixtureReceipt(h)
	r.FirstReceipt = &receipt
	r.LastReceipt = &receipt
	if e = s.save(ctx, r, "synthetic_receipted_plan_fixture"); e != nil {
		t.Fatal(e)
	}
	identity := s.config.Profile.Identity
	agent := AgentPlan{Protocol: "agent-adoption/v1", InstallationID: s.config.InstallationID, AgentRoot: filepath.Join(t.TempDir(), "plan-bound-agent"), Profile: managed.Profile{ExpectedDeviceID: &identity.DeviceID, ExpectedTenantID: identity.TenantID, ExpectedStoreID: identity.StoreID, Origin: s.config.Profile.Origin, IntervalSeconds: 5400, Source: source.Config{Host: "127.0.0.1", Port: 3306, Database: "gerente", User: "fixture_reader", SourceStore: 4, Timezone: "America/Sao_Paulo"}}}
	if e = s.BindAgentPlan(ctx, agent); e != nil {
		t.Fatal(e)
	}
	other := agent
	other.Profile.Source.User = "different_reader"
	if e = s.BindAgentPlan(ctx, other); !errors.Is(e, ErrState) {
		t.Fatal("agent plan retarget allowed")
	}
	hash, _ := agent.Digest()
	effect, e := s.BeginEffect(ctx, ProtectDatabase, hash)
	if e != nil {
		t.Fatal(e)
	}
	if s.Close() != nil {
		t.Fatal("close")
	}
	s, e = Open(ctx, root)
	if e != nil {
		t.Fatal(e)
	}
	recovered, e := s.Inspect(ctx)
	if e != nil || recovered.JourneyPlans == nil || recovered.JourneyPlans.Agent == nil || recovered.NativeEffects[len(recovered.NativeEffects)-1].ID != effect.ID {
		t.Fatal("original context lost on reopen", e)
	}
	restoredHash, _ := recovered.JourneyPlans.Agent.Digest()
	if restoredHash != hash {
		t.Fatal("wrong recovered public target")
	}
	recovered.JourneyPlans.Agent.Profile.Source.User = "mutated_inspection_only"
	again, _ := s.Inspect(ctx)
	if again.JourneyPlans.Agent.Profile.Source.User != "fixture_reader" {
		t.Fatal("inspection leaked mutable storage")
	}
	observation, e := s.AdoptAgent(ctx, effect.ID, agent, []byte("synthetic-plan-bound-password"))
	if e != nil {
		t.Fatal(e)
	}
	evidence, e := observation.Digest()
	if e != nil {
		t.Fatal(e)
	}
	if e = s.ResolveEffect(ctx, effect.ID, "confirmed", evidence); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Advance(ctx, AwaitingDatabase, DatabaseVerified); e != nil {
		t.Fatal(e)
	}
	trial := agent.InstallationID
	service := serviceproof.Plan{Service: serviceproof.Agent, Executable: `C:\Program Files\CRMF\versions\0.2.0\agent.exe`, StateRoot: agent.AgentRoot, ExecutableSHA256: strings.Repeat("c", 64), ServiceSIDType: 1, StartupTrial: &trial}
	if e = s.BindAgentServicePlan(ctx, service, "0.2.1"); !errors.Is(e, ErrState) {
		t.Fatal("version selector escaped original file")
	}
	if e = s.BindAgentServicePlan(ctx, service, "0.2.0"); e != nil {
		t.Fatal(e)
	}
	if e = s.BindAgentServicePlan(ctx, service, "0.2.0"); e != nil {
		t.Fatal("same service bind not idempotent", e)
	}
	changed := service
	changed.ExecutableSHA256 = strings.Repeat("d", 64)
	badHash, _ := changed.Digest()
	if _, e = s.BeginEffect(ctx, RegisterAgent, badHash); !errors.Is(e, ErrState) {
		t.Fatal("agent registration escaped bound code")
	}
	serviceHash, _ := service.Digest()
	if _, e = s.BeginEffect(ctx, RegisterAgent, serviceHash); e != nil {
		t.Fatal(e)
	}
}
func TestLegacyStartedJournalCannotAcquirePlanBindingByUpgrade(t *testing.T) {
	s, _ := nativeServiceFixture(t)
	ctx := context.Background()
	if _, e := s.BeginEffect(ctx, InstallUpdater, strings.Repeat("a", 64)); e != nil {
		t.Fatal(e)
	}
	p := serviceproof.Plan{Service: serviceproof.Updater, Executable: `C:\Program Files\CRMF\updater.exe`, StateRoot: s.root, ExecutableSHA256: strings.Repeat("a", 64)}
	if e := s.BindUpdaterPlan(ctx, p); !errors.Is(e, ErrState) {
		t.Fatal("legacy journal silently promoted")
	}
}
