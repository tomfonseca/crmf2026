package agentcontrol

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

type SyncFailure struct {
	At     string `json:"at"`
	Track  string `json:"track"`
	Stage  string `json:"stage"`
	Reason string `json:"reason"`
	Day    string `json:"day,omitempty"`
}
type SyncCycle struct {
	At     string `json:"at"`
	MS     int64  `json:"ms"`
	Result string `json:"result"`
}
type SyncDay struct {
	Day    string `json:"day"`
	Result string `json:"result"`
	Rows   int64  `json:"rows"`
	At     string `json:"at"`
}

func FailureCode(stage, reason string) bool {
	switch stage {
	case "ciclo", "heartbeat", "cold_send", "cold_receipt", "cold_spool", "cold_state", "cold_read":
	default:
		return false
	}
	switch reason {
	case "day_still_hot", "checksum_mismatch", "invalid", "canceled", "timeout", "identity_mismatch", "denied", "limited", "invalid_response", "unavailable", "local_state", "prazo_ciclo":
		return true
	}
	if strings.HasPrefix(reason, "http_") && len(reason) == 8 {
		n, e := strconv.Atoi(reason[5:])
		return e == nil && n >= 100 && n <= 599
	}
	return false
}
func validDay(s string) bool {
	t, e := time.Parse(time.DateOnly, s)
	return e == nil && t.Format(time.DateOnly) == s
}
func (s SyncTelemetry) validDetails() bool {
	if len(s.Failures) > 5 || len(s.CycleLog) > 40 || len(s.HistoryDays) > 40 {
		return false
	}
	for i, f := range s.Failures {
		if !syncStamp(f.At) || (f.Track != "hot" && f.Track != "cold") || !FailureCode(f.Stage, f.Reason) || f.Day != "" && !validDay(f.Day) {
			return false
		}
		if i > 0 {
			a, _ := time.Parse(time.RFC3339, s.Failures[i-1].At)
			b, _ := time.Parse(time.RFC3339, f.At)
			if b.After(a) {
				return false
			}
		}
	}
	if len(s.CycleLog) > 0 && len(s.CycleLog) != len(s.Cycles) {
		return false
	}
	for i, c := range s.CycleLog {
		if !syncStamp(c.At) || c.MS < 0 || c.MS > 9007199254740991 || len(c.Result) != 1 || c.Result[0] != s.Cycles[i] {
			return false
		}
	}
	seen := map[string]bool{}
	for _, d := range s.HistoryDays {
		if !validDay(d.Day) || !syncStamp(d.At) || d.Rows < 0 || d.Rows > 9007199254740991 || seen[d.Day] {
			return false
		}
		seen[d.Day] = true
		switch d.Result {
		case "applied", "empty", "failed", "pending":
		default:
			return false
		}
	}
	return true
}
func validDetailObjects(m map[string]json.RawMessage) bool {
	for name, required := range map[string][]string{"failures": {"at", "track", "stage", "reason"}, "cycle_log": {"at", "ms", "result"}, "history_days": {"day", "result", "rows", "at"}} {
		raw, ok := m[name]
		if !ok {
			continue
		}
		var items []json.RawMessage
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, &items) != nil {
			return false
		}
		for _, raw := range items {
			var optional []string
			if name == "failures" {
				optional = []string{"day"}
			}
			obj, e := objectOptional(raw, optional, required...)
			if e != nil {
				return false
			}
			for _, v := range obj {
				if bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
					return false
				}
			}
			if v, ok := obj["day"]; ok && bytes.Equal(v, []byte(`""`)) {
				return false
			}
		}
	}
	return true
}
func HeartbeatLimit(schema int) int {
	if schema == 5 {
		return 8192
	}
	return 4096
}
func validSyncVersion(t *Telemetry, schema int) bool {
	if t == nil || t.Sync == nil {
		return false
	}
	if schema == 5 {
		return true
	}
	b, _ := json.Marshal(t.Sync)
	return len(b) <= 1024 && len(t.Sync.Failures) == 0 && len(t.Sync.CycleLog) == 0 && len(t.Sync.HistoryDays) == 0
}

// BoundDetails preserves the most recent evidence within the negotiated budget.
// Detailed cycle entries remain aligned with cycles; scalar freshness is untouched.
func (s *SyncTelemetry) BoundDetails() {
	if len(s.Failures) > 5 {
		s.Failures = s.Failures[:5]
	}
	if len(s.HistoryDays) > 40 {
		s.HistoryDays = s.HistoryDays[:40]
	}
	if len(s.CycleLog) > 40 {
		s.CycleLog = s.CycleLog[len(s.CycleLog)-40:]
	}
	if len(s.Cycles) > 40 {
		s.Cycles = s.Cycles[len(s.Cycles)-40:]
	}
	for {
		b, _ := json.Marshal(s)
		if len(b) <= MaxSyncBytes {
			return
		}
		if len(s.HistoryDays) > 1 && len(s.HistoryDays) >= len(s.CycleLog) {
			s.HistoryDays = s.HistoryDays[:len(s.HistoryDays)-1]
		} else if len(s.CycleLog) > 1 {
			s.CycleLog = s.CycleLog[1:]
			s.Cycles = s.Cycles[1:]
		} else if len(s.HistoryDays) > 0 {
			s.HistoryDays = nil
		} else {
			return
		}
	}
}

// LegacySync drops only v5 additions when talking to a v4 central.
func LegacySync(s SyncTelemetry) SyncTelemetry {
	s.Failures = nil
	s.CycleLog = nil
	s.HistoryDays = nil
	return s
}
