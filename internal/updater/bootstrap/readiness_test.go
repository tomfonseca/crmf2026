package bootstrap

import (
	"github.com/google/uuid"
	"strings"
	"testing"
	"time"
)

func TestReadinessDigestRefusesPartialOrPassiveAssertions(t *testing.T) {
	o := AgentReadinessObservation{Protocol: "agent-readiness-observation/v1", EffectID: uuid.New(), InstallationID: uuid.New(), Identity: fixtureProfile().Identity, TargetSHA256: strings.Repeat("a", 64), AgentPlanSHA256: strings.Repeat("b", 64), ServiceObservationSHA256: strings.Repeat("c", 64), ConfigurationVersion: strings.Repeat("d", 64), Version: "0.2.0", PID: 42, ProcessStamp: "fixture-only", ServerTime: time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC)}
	if _, e := o.Digest(); e == nil {
		t.Fatal("passive proof promoted")
	}
	o.PublisherVerified = true
	o.ActualAccountVerified = true
	o.DatabaseVerified = true
	o.OriginalIdentity = true
	o.CentralHeartbeatAcknowledged = true
	first, e := o.Digest()
	if e != nil {
		t.Fatal(e)
	}
	for _, strip := range []func(*AgentReadinessObservation){func(p *AgentReadinessObservation) { p.PublisherVerified = false }, func(p *AgentReadinessObservation) { p.ActualAccountVerified = false }, func(p *AgentReadinessObservation) { p.DatabaseVerified = false }, func(p *AgentReadinessObservation) { p.OriginalIdentity = false }, func(p *AgentReadinessObservation) { p.CentralHeartbeatAcknowledged = false }} {
		partial := o
		strip(&partial)
		if _, e = partial.Digest(); e == nil {
			t.Fatal("partial assertion became readiness")
		}
	}
	changed := o
	changed.EffectID = uuid.New()
	last, e := changed.Digest()
	if e != nil || last == first {
		t.Fatal("original effect not bound")
	}
	// A digest remains a change detector, NOT authentication/native acceptance.
}
