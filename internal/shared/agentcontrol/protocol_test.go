package agentcontrol

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

func configFixture() Config {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	interval := 5400
	c := Config{Schema: 1, Identity: rawprotocol.Identity{DeviceID: uuid.New(), TenantID: uuid.New(), StoreID: uuid.New()}, ServerTime: now, SessionExpires: now.Add(15 * time.Minute), HotInterval: &interval, HeartbeatInterval: 60, Commands: []string{}}
	c.Version = c.Digest()
	return c
}
func TestConfigBoundedStrictObservationOnly(t *testing.T) {
	c := configFixture()
	data, _ := json.Marshal(c)
	if _, e := DecodeConfig(data); e != nil {
		t.Fatal(e)
	}
	variants := [][]byte{append(bytes.Clone(data), []byte(` {}`)...), bytes.Replace(data, []byte(`"schema_version":1`), []byte(`"schema_version":1,"schema_version":1`), 1), bytes.Replace(data, []byte(`"schema_version":1`), []byte(`"Schema_version":1`), 1), bytes.Replace(data, []byte(`"commands":[]`), []byte(`"commands":null`), 1), bytes.Replace(data, []byte(`"commands":[]`), []byte(`"commands":["resync_stream"]`), 1), bytes.Replace(data, []byte(`"capture_authorized":false`), []byte(`"capture_authorized":true`), 1), bytes.Replace(data, []byte(`"connector_available":false`), []byte(`"connector_available":true`), 1), bytes.Replace(data, []byte(`"schema_version":1`), []byte(`"schema_version":null`), 1), bytes.Replace(data, []byte(`"schema_version":1`), []byte(`"schema_version":2`), 1), bytes.Replace(data, []byte(`"hot_interval_seconds":5400`), []byte(`"hot_interval_seconds":0`), 1), bytes.Replace(data, []byte(`"hot_interval_seconds":5400`), []byte(`"hot_interval_seconds":2147483648`), 1), bytes.Replace(data, []byte(`12:00:00Z`), []byte(`12:00:00+00:00`), 1), bytes.Repeat([]byte("x"), 4097)}
	for i, b := range variants {
		if _, e := DecodeConfig(b); e == nil {
			t.Fatal("unsafe config accepted", i)
		}
	}
}
func TestConfigUnknownIntervalAndClockAreNotBusinessAuthority(t *testing.T) {
	c := configFixture()
	before := c.Version
	c.ServerTime = c.ServerTime.Add(time.Second)
	data, _ := json.Marshal(c)
	if _, e := DecodeConfig(data); e != nil || c.Digest() != before {
		t.Fatal("clock sample changed stable policy")
	}
	c.HotInterval = nil
	c.Version = c.Digest()
	data, _ = json.Marshal(c)
	if _, e := DecodeConfig(data); e != nil || c.Version == before {
		t.Fatal("unknown interval invented/defaulted")
	}
	c.SessionExpires = c.ServerTime.Add(16 * time.Minute)
	if c.Valid() {
		t.Fatal("unbounded session authority")
	}
	c.SessionExpires = c.ServerTime
	if c.Valid() {
		t.Fatal("expired session")
	}
}
func TestHeartbeatRejectsExtraNullSensitiveAndUnboundedFields(t *testing.T) {
	for _, version := range []string{"dev", "0.0.1", "65535.1.2"} {
		h := Heartbeat{Schema: 1, AgentVersion: version, Arch: "amd64"}
		b, _ := json.Marshal(h)
		if _, e := DecodeHeartbeat(b); e != nil {
			t.Fatal(e)
		}
	}
	for _, b := range []string{`{}`, `{"schema_version":1,"agent_version":"dev","arch":"arm64"}`, `{"schema_version":1,"agent_version":"dev","arch":null}`, `{"schema_version":1,"agent_version":"dev","arch":"386","password":"DO_NOT_STORE"}`, `{"schema_version":1,"agent_version":"dev","agent_version":"1.0.0","arch":"386"}`, `{"schema_version":1,"agent_version":"01.0.0","arch":"386"}`, `{"schema_version":1,"agent_version":"65536.0.0","arch":"386"}`, `{"schema_version":1,"agent_version":"v1.0.0","arch":"386"}`} {
		if _, e := DecodeHeartbeat([]byte(b)); e == nil {
			t.Fatal("unsafe heartbeat accepted")
		}
	}
}
