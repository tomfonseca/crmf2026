package journey

import (
	"github.com/crmf/crmf/internal/installer/journeywire"
	"github.com/crmf/crmf/internal/installer/serviceproof"
	"github.com/crmf/crmf/internal/shared/installprotocol"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/crmf/crmf/internal/updater/bootstrap"
	"github.com/google/uuid"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func viewFixture() bootstrap.Inspection {
	id := rawprotocol.Identity{DeviceID: uuid.New(), TenantID: uuid.New(), StoreID: uuid.New()}
	now := time.Now().UTC()
	d := &installprotocol.Destination{Protocol: installprotocol.PreflightProtocol, Identity: id, NetworkName: "Synthetic network", StoreName: "Synthetic store", DeviceName: "Synthetic device", ERP: "linx_big", Timezone: "America/Sao_Paulo", SourceStore: 4, HotInterval: 5400, ServerTime: now, ExpiresAt: now.Add(time.Hour)}
	return bootstrap.Inspection{Status: bootstrap.Status{InstallationID: uuid.New(), Identity: id, Phase: "initialized", Stage: bootstrap.AwaitingDatabase}, Destination: d}
}
func add(v *bootstrap.Inspection, k bootstrap.EffectKind, outcome string) {
	v.NativeEffects = append(v.NativeEffects, bootstrap.Effect{ID: uuid.New(), Kind: k, Outcome: outcome, TargetSHA256: strings.Repeat("a", 64), EvidenceSHA256: strings.Repeat("b", 64), DispatchVersion: 1, Attempted: true})
}
func TestJourneyMapsOriginalStepsWithoutInventedReadiness(t *testing.T) {
	v := viewFixture()
	check := func(phase string, next journeywire.Operation) {
		t.Helper()
		s := snapshot(v)
		if s.Phase != phase || s.Next != next || s.ActualAccountVerified || s.AgentPresenceConfirmed {
			t.Fatal("wrong original step or fabricated readiness", s.Phase, s.Next)
		}
	}
	check("Updater", journeywire.InstallUpdater)
	add(&v, bootstrap.InstallUpdater, "confirmed")
	check("Updater", journeywire.Pair)
	v.Phase = "pair_attempted"
	check("Interrupted", journeywire.Resume)
	v.Phase = "paired"
	check("Updater", journeywire.StartUpdater)
	add(&v, bootstrap.StartUpdater, "pending")
	check("Receipt", journeywire.ObserveUpdater)
	v.NativeEffects[1].Outcome = "confirmed"
	v.FirstHeartbeatConfirmed = true
	check("Database", journeywire.ProtectAgent)
	add(&v, bootstrap.ProtectDatabase, "confirmed")
	check("Interrupted", journeywire.Resume)
	v.Stage = bootstrap.DatabaseVerified
	check("Agent", journeywire.RegisterAgent)
	add(&v, bootstrap.RegisterAgent, "confirmed")
	check("Interrupted", journeywire.Resume)
	v.Stage = bootstrap.AgentRegistered
	check("Agent", journeywire.StartAgent)
	add(&v, bootstrap.StartAgent, "pending")
	check("Readiness", journeywire.Verify)
	v.NativeEffects[4].Outcome = "confirmed"
	check("Interrupted", journeywire.Resume)
	v.Stage = bootstrap.Complete
	v.AcknowledgedStage = bootstrap.Complete
	check("Readiness", journeywire.Verify)
}
func TestDatabasePlanUsesOnlyOriginalCentralStore(t *testing.T) {
	v := viewFixture()
	x := &Executor{config: Config{Origin: "https://synthetic.invalid", Agent: serviceproof.Plan{StateRoot: filepath.Join(t.TempDir(), "agent")}}}
	p, e := x.agentPlan(v, &journeywire.Database{Server: "127.0.0.1", Port: "3306", Database: "gerente", User: "synthetic_reader"})
	if e != nil {
		t.Fatal(e)
	}
	if p.Profile.Source.SourceStore != 4 || p.InstallationID != v.InstallationID || *p.Profile.ExpectedDeviceID != v.DeviceID {
		t.Fatal("retargeted central destination")
	}
	for _, db := range []*journeywire.Database{{Server: "example.org", Port: "3306", Database: "gerente", User: "synthetic_reader"}, {Server: "127.0.0.1", Port: "03306", Database: "gerente", User: "synthetic_reader"}, {Server: "127.0.0.1", Port: "3306", Database: "other", User: "synthetic_reader"}, {Server: "127.0.0.1", Port: "3306", Database: "gerente", User: "root"}} {
		if _, e = x.agentPlan(v, db); e == nil {
			t.Fatal("invalid database metadata accepted")
		}
	}
}
