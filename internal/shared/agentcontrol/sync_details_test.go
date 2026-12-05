package agentcontrol

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func detailHeartbeat() Heartbeat {
	h := syncHeartbeat()
	h.Schema = 5
	h.Telemetry.Sync.Failures = []SyncFailure{{At: "2026-01-01T12:00:00Z", Track: "cold", Stage: "cold_send", Reason: "http_429", Day: "2025-12-30"}}
	h.Telemetry.Sync.Cycles = "f"
	h.Telemetry.Sync.CycleLog = []SyncCycle{{At: "2026-01-01T12:00:00Z", MS: 120, Result: "f"}}
	h.Telemetry.Sync.HistoryDays = []SyncDay{{Day: "2025-12-30", Result: "failed", At: "2026-01-01T12:00:00Z"}}
	return h
}
func TestSyncDetailsExactAndLegacy(t *testing.T) {
	h := detailHeartbeat()
	raw, _ := json.Marshal(h)
	if _, e := DecodeHeartbeat(raw); e != nil {
		t.Fatal(e)
	}
	h.Schema = 4
	if h.Valid() {
		t.Fatal("v5 details sent as v4")
	}
	*h.Telemetry.Sync = LegacySync(*h.Telemetry.Sync)
	raw, _ = json.Marshal(h)
	if _, e := DecodeHeartbeat(raw); e != nil {
		t.Fatal("v4 downgrade", e)
	}
	good, _ := json.Marshal(detailHeartbeat())
	for _, bad := range []string{
		strings.Replace(string(good), `"http_429"`, `"SQL SELECT password"`, 1),
		strings.Replace(string(good), `"http_429"`, `"http_600"`, 1),
		strings.Replace(string(good), `"cold_send"`, `"sql text"`, 1),
		strings.Replace(string(good), `"rows":0`, `"rows":-1`, 1),
		strings.Replace(string(good), `"ms":120`, `"ms":null`, 1),
		strings.Replace(string(good), `"ms":120`, `"ms":1,"ms":2`, 1),
		strings.Replace(string(good), `"ms":120`, `"ms":1,"sql":"secret"`, 1),
		strings.Replace(string(good), `"track":"cold"`, `"track":"unknown"`, 1),
		strings.Replace(string(good), `"result":"f"`, `"result":"p"`, 1),
		strings.Replace(string(good), `"day":"2025-12-30"`, `"day":"2025-02-30"`, 1),
		strings.Replace(string(good), `"failures":[{`, `"failures":[null,{`, 1),
	} {
		if _, e := DecodeHeartbeat([]byte(bad)); e == nil {
			t.Fatal("accepted malformed details", bad)
		}
	}
	h = detailHeartbeat()
	for i := 0; i < 5; i++ {
		h.Telemetry.Sync.Failures = append(h.Telemetry.Sync.Failures, h.Telemetry.Sync.Failures[0])
	}
	if h.Valid() {
		t.Fatal("accepted sixth failure")
	}
}
func TestSyncDetailsWorstCaseBoundAndAlignment(t *testing.T) {
	h := detailHeartbeat()
	s := h.Telemetry.Sync
	s.Cycles = strings.Repeat("f", 40)
	s.CycleLog = nil
	s.HistoryDays = nil
	for i := 0; i < 40; i++ {
		s.CycleLog = append(s.CycleLog, SyncCycle{At: "2100-12-31T23:59:59.999999999-03:00", MS: 9007199254740991, Result: "f"})
		s.HistoryDays = append(s.HistoryDays, SyncDay{Day: fmt.Sprintf("2026-01-%02d", i%28+1), At: "2100-12-31T23:59:59.999999999-03:00", Rows: 9007199254740991, Result: "applied"})
	}
	// Use distinct dates, rather than invalid duplicate days, for the boundary fixture.
	s.HistoryDays = s.HistoryDays[:28]
	for len(s.Failures) < 5 {
		s.Failures = append(s.Failures, s.Failures[0])
	}
	s.BoundDetails()
	BoundHeartbeat(&h)
	raw, _ := json.Marshal(h)
	sr, _ := json.Marshal(s)
	if len(sr) > 3072 || len(raw) > 8192 || !h.Valid() || len(s.CycleLog) != len(s.Cycles) || len(s.HistoryDays) == 0 || len(s.Failures) != 5 {
		t.Fatalf("bound sync=%d heartbeat=%d %+v", len(sr), len(raw), s)
	}
	if _, e := DecodeHeartbeat(raw); e != nil {
		t.Fatal(e)
	}
	for _, version := range []int{4, 5} {
		h := syncHeartbeat()
		h.Schema = version
		raw, _ := json.Marshal(h)
		raw = append(raw, []byte(strings.Repeat(" ", HeartbeatLimit(version)-len(raw)))...)
		if _, e := DecodeHeartbeat(raw); e != nil {
			t.Fatal("exact limit", version, e)
		}
		if _, e := DecodeHeartbeat(append(raw, ' ')); e == nil {
			t.Fatal("over limit", version)
		}
	}
}
