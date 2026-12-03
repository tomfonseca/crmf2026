//go:build windows

package bootstrap

import (
	"context"
	"testing"
)

func TestDatabasePlanCannotOverrideOriginalCentralStoreTimezoneOrCadence(t *testing.T) {
	ctx := context.Background()
	s, plan := nativeAdoptionFixture(t)
	cfg, e := s.DatabaseConfiguration(ctx, plan)
	if e != nil || cfg.SourceStore != 4 {
		t.Fatal("central database plan not available", e)
	}
	for _, change := range []func(*AgentPlan){func(p *AgentPlan) { p.Profile.Source.SourceStore++ }, func(p *AgentPlan) { p.Profile.IntervalSeconds++ }, func(p *AgentPlan) { p.Profile.Source.Timezone = "UTC" }} {
		wrong := plan
		change(&wrong)
		if _, e = s.DatabaseConfiguration(ctx, wrong); e == nil {
			t.Fatal("editable field overrode central destination")
		}
	}
	copy := s.Profile()
	copy.Destination.SourceStore++
	if s.Profile().Destination.SourceStore != 4 {
		t.Fatal("profile getter exposed mutable central binding")
	}
	// Reading an old profile is supported, but absence of original central
	// extraction facts never authorizes invention/promotion during agent adoption.
	original := s.config.Profile.Destination
	s.config.Profile.Destination = nil
	if _, e = s.DatabaseConfiguration(ctx, plan); e == nil {
		t.Fatal("legacy profile invented source binding")
	}
	s.config.Profile.Destination = original
	// No ERP connection or password supplied in this metadata-only fixture.
}
