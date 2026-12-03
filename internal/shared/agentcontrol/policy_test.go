package agentcontrol

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"

	"github.com/crmf/crmf/internal/testlegacyconfig"
)

func TestConfigLegacyBytesMatchInstalledCee1340(t *testing.T) {
	for _, unknownInterval := range []bool{false, true} {
		c := configFixture()
		if unknownInterval {
			c.HotInterval = nil
			c.Version = c.Digest()
		}
		raw, e := json.Marshal(c)
		if e != nil {
			t.Fatal(e)
		}
		installed, e := testlegacyconfig.DecodeConfig(raw)
		if e != nil || installed.Digest() != c.Version {
			t.Fatal("installed decoder rejected legacy bytes or digest", e)
		}
		want, e := json.Marshal(installed)
		if e != nil || !bytes.Equal(raw, want) {
			t.Fatal("legacy bytes differ from installed struct encoding", e)
		}
		from, realtime := "2026-05-01", false
		c.HistoryFrom, c.Realtime = &from, &realtime
		c.Version = c.Digest()
		raw, _ = json.Marshal(c)
		if _, e = testlegacyconfig.DecodeConfig(raw); e == nil {
			t.Fatal("frozen installed decoder unexpectedly accepts extension")
		}
	}
}

func TestConfigOptionalPolicyAndLegacyDigest(t *testing.T) {
	c := configFixture()
	legacy := sha256.Sum256([]byte("CRMF/device-observation-config/v1\x00" + c.DeviceID.String() + "\x00" + c.TenantID.String() + "\x00" + c.StoreID.String() + "\x005400\x0060\x00capture=false\x00connector=false\x00commands=[]"))
	if c.Digest() != hex.EncodeToString(legacy[:]) {
		t.Fatal("legacy digest changed")
	}
	from, realtime := "2026-05-01", false
	seen := map[string]bool{c.Digest(): true}
	for _, change := range []func(){
		func() { c.HistoryFrom = &from },
		func() { c.Realtime = &realtime },
		func() { realtime = true },
		func() { from = "2025-11-01" },
		func() { c.HistoryFrom = nil },
	} {
		change()
		c.Version = c.Digest()
		if seen[c.Version] {
			t.Fatal("policy change did not change digest")
		}
		seen[c.Version] = true
		raw, e := json.Marshal(c)
		if e != nil {
			t.Fatal(e)
		}
		decoded, e := DecodeConfig(raw) // This is the agent deviceclient decoder.
		if e != nil || !decoded.Valid() || decoded.Digest() != c.Digest() {
			t.Fatal("optional policy rejected by agent decoder", e)
		}
	}
	c = configFixture()
	raw, _ := json.Marshal(c)
	if bytes.Contains(raw, []byte("history_from")) || bytes.Contains(raw, []byte("realtime")) {
		t.Fatal("optional policy emitted for legacy config")
	}
	// Nullable new fields have exactly the same meaning as absence.
	raw = bytes.Replace(raw, []byte(`"commands":[]`), []byte(`"commands":[],"history_from":null,"realtime":null`), 1)
	if _, e := DecodeConfig(raw); e != nil {
		t.Fatal("nullable policy rejected", e)
	}
}

func TestConfigRejectsMalformedOptionalPolicy(t *testing.T) {
	for _, from := range []string{"", "2026-02-29", "2026-1-01", "2026-13-01", "2026-05-01T00:00:00Z", "2026-05-01\x00realtime=true"} {
		c := configFixture()
		c.HistoryFrom = &from
		c.Version = c.Digest()
		if c.Valid() {
			t.Fatalf("invalid civil date accepted: %q", from)
		}
	}
	c := configFixture()
	raw, _ := json.Marshal(c)
	for _, fields := range []string{
		`"history_from":10`, `"realtime":"false"`, `"Realtime":false`,
		`"history_from":null,"history_from":null`, `"realtime":null,"realtime":null`,
		`"extra":null`,
	} {
		bad := bytes.Replace(raw, []byte(`"commands":[]`), []byte(`"commands":[],`+fields), 1)
		if _, e := DecodeConfig(bad); e == nil {
			t.Fatalf("ambiguous optional policy accepted: %s", fields)
		}
	}
	// Optional fields cannot stand in for missing required ones.
	bad := bytes.Replace(raw, []byte(`"commands":[]`), []byte(`"realtime":null`), 1)
	if _, e := DecodeConfig(bad); e == nil {
		t.Fatal("missing legacy required field accepted")
	}
	from := "2026-05-01"
	c.HistoryFrom = &from
	if c.Valid() {
		t.Fatal("policy accepted with stale digest")
	}
}
