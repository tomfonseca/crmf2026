package agentcontrol

import (
	"encoding/json"
	"testing"
)

func TestDeltaCapabilityLists(t *testing.T) {
	for _, tt := range []struct {
		value string
		want  ConfigCapabilities
	}{
		{"delta-sync-v1", ConfigCapabilities{DeltaSync: true}},
		{"effective-policy-v1,delta-sync-v1", ConfigCapabilities{EffectivePolicy: true, DeltaSync: true}},
		{"delta-sync-v1, effective-policy-v1", ConfigCapabilities{EffectivePolicy: true, DeltaSync: true}},
		{"\t effective-policy-v1 \t, delta-sync-v1\t", ConfigCapabilities{EffectivePolicy: true, DeltaSync: true}},
		{"delta-sync-v1,unknown", ConfigCapabilities{}},
		{"delta-sync-v1,delta-sync-v1", ConfigCapabilities{}},
		{"effective-policy-v1,effective-policy-v1", ConfigCapabilities{}},
		{"delta-sync-v1,", ConfigCapabilities{}},
		{",delta-sync-v1", ConfigCapabilities{}},
		{"DELTA-SYNC-V1", ConfigCapabilities{}},
		{"delta-sync-v1\n", ConfigCapabilities{}},
	} {
		if got := ParseConfigCapabilities([]string{tt.value}); got != tt.want {
			t.Errorf("%q: got %+v want %+v", tt.value, got, tt.want)
		}
	}
	if got := ParseConfigCapabilities([]string{DeltaSyncCapability, EffectivePolicyCapability}); got != (ConfigCapabilities{}) {
		t.Fatal("repeated headers accepted")
	}
}

func TestCaptureRequiresExtendedPolicyAndNewDigest(t *testing.T) {
	c := configFixture()
	legacy := c.Version
	c.CaptureAuthorized = true
	c.Version = c.Digest()
	if c.Valid() || c.Version == legacy {
		t.Fatal("legacy capture accepted or digest ignored authority")
	}
	from, realtime := "2026-05-01", false
	c.HistoryFrom, c.Realtime = &from, &realtime
	c.CaptureAuthorized = false
	c.Version = c.Digest()
	observation := c.Version
	c.CaptureAuthorized = true
	if c.Valid() {
		t.Fatal("capture accepted with stale observation digest")
	}
	c.Version = c.Digest()
	if !c.Valid() || c.Version == observation {
		t.Fatal("extended capture rejected or digest unchanged")
	}
	raw, _ := json.Marshal(c)
	if _, e := DecodeConfig(raw); e != nil {
		t.Fatal("agent decoder rejected capture", e)
	}
	for _, change := range []func(*Config){
		func(c *Config) { c.HistoryFrom = nil },
		func(c *Config) { c.Realtime = nil },
		func(c *Config) { c.HotInterval = nil },
		func(c *Config) { c.ConnectorAvailable = true },
		func(c *Config) { c.Commands = []string{"capture"} },
	} {
		bad := c
		change(&bad)
		bad.Version = bad.Digest()
		if bad.Valid() {
			t.Fatal("incomplete or overprivileged capture config accepted")
		}
	}
	c.CaptureAuthorized = false
	if c.Valid() {
		t.Fatal("authority removed without updating digest")
	}
	c.Version = c.Digest()
	if !c.Valid() || c.Version != observation {
		t.Fatal("disabled capture changed observation digest")
	}
}
