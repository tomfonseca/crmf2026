package agentcontrol

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"

	"github.com/crmf/crmf/internal/shared/machineinfo"
)

const HeartbeatSyncCapability = "heartbeat-sync-v4"
const HeartbeatSyncV5Capability = "heartbeat-sync-v5"
const MaxSyncBytes = 3 * 1024

// SyncTelemetry contains only bounded operational metadata. Unknown is omitted.
// History remains absent until the backfill coordinator can prove coverage.
type SyncTelemetry struct {
	IntervalSeconds int           `json:"interval_seconds"`
	Mode            string        `json:"mode"`
	LastCycleAt     string        `json:"last_cycle_at,omitempty"`
	LastCycleMS     *int64        `json:"last_cycle_ms,omitempty"`
	NextCycleAt     string        `json:"next_cycle_at,omitempty"`
	DataThrough     string        `json:"data_through,omitempty"`
	HourCheck       *HourCheck    `json:"hour_check,omitempty"`
	History         *SyncHistory  `json:"history,omitempty"`
	Failures        []SyncFailure `json:"failures,omitempty"`
	CycleLog        []SyncCycle   `json:"cycle_log,omitempty"`
	HistoryDays     []SyncDay     `json:"history_days,omitempty"`
	Cycles          string        `json:"cycles"`
	SpoolVolume     string        `json:"spool_volume,omitempty"`
	ERPLastReadAt   string        `json:"erp_last_read_at,omitempty"`
}
type HourCheck struct {
	State string `json:"state"`
	Hour  string `json:"hour"`
}
type SyncHistory struct {
	MonthsTarget int `json:"months_target"`
	MonthsDone   int `json:"months_done"`
	Percent      int `json:"percent"`
}

func syncStamp(s string) bool {
	t, e := time.Parse(time.RFC3339, s)
	return e == nil && !t.IsZero() && len(s) <= 35
}
func (s SyncTelemetry) Valid() bool {
	if s.IntervalSeconds < 1 || s.IntervalSeconds > 2147483647 || len(s.Cycles) > 40 || strings.Trim(s.Cycles, "aprf") != "" {
		return false
	}
	switch s.Mode {
	case "delta", "initial", "repair", "idle", "blocked":
	default:
		return false
	}
	for _, stamp := range []string{s.LastCycleAt, s.NextCycleAt, s.DataThrough, s.ERPLastReadAt} {
		if stamp != "" && !syncStamp(stamp) {
			return false
		}
	}
	if s.LastCycleMS != nil && (*s.LastCycleMS < 0 || *s.LastCycleMS > 9007199254740991) {
		return false
	}
	if s.SpoolVolume != "" && (len(s.SpoolVolume) != 2 || s.SpoolVolume[0] < 'A' || s.SpoolVolume[0] > 'Z' || s.SpoolVolume[1] != ':') {
		return false
	}
	if h := s.HourCheck; h != nil {
		if !syncStamp(h.Hour) {
			return false
		}
		t, _ := time.Parse(time.RFC3339, h.Hour)
		if t.Minute() != 0 || t.Second() != 0 || t.Nanosecond() != 0 {
			return false
		}
		switch h.State {
		case "ok", "repairing", "pending":
		default:
			return false
		}
	}
	if h := s.History; h != nil && (h.MonthsTarget < 1 || h.MonthsTarget > 1200 || h.MonthsDone < 0 || h.MonthsDone > h.MonthsTarget || h.Percent < 0 || h.Percent > 100) {
		return false
	}
	if !s.validDetails() {
		return false
	}
	b, e := json.Marshal(s)
	return e == nil && len(b) <= MaxSyncBytes
}
func decodeSync(data []byte) (*SyncTelemetry, error) {
	if len(data) > MaxSyncBytes {
		return nil, ErrInvalid
	}
	m, e := objectOptional(data, []string{"last_cycle_at", "last_cycle_ms", "next_cycle_at", "data_through", "hour_check", "history", "spool_volume", "erp_last_read_at", "failures", "cycle_log", "history_days"}, "interval_seconds", "mode", "cycles")
	if e != nil {
		return nil, ErrInvalid
	}
	for _, v := range m {
		if bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return nil, ErrInvalid
		}
	}
	for name, keys := range map[string][]string{"hour_check": {"state", "hour"}, "history": {"months_target", "months_done", "percent"}} {
		if raw, ok := m[name]; ok {
			nested, e := object(raw, keys...)
			if e != nil {
				return nil, ErrInvalid
			}
			for _, v := range nested {
				if bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
					return nil, ErrInvalid
				}
			}
		}
	}
	if !validDetailObjects(m) {
		return nil, ErrInvalid
	}
	var s SyncTelemetry
	if json.Unmarshal(data, &s) != nil || !s.Valid() {
		return nil, ErrInvalid
	}
	// Optional fields must be omitted rather than represented by empty strings.
	for _, name := range []string{"last_cycle_at", "next_cycle_at", "data_through", "spool_volume", "erp_last_read_at"} {
		if raw, ok := m[name]; ok && bytes.Equal(bytes.TrimSpace(raw), []byte(`""`)) {
			return nil, ErrInvalid
		}
	}
	return &s, nil
}

// BoundHeartbeat trims optional inventory detail, never synchronization evidence.
// Keep the spool's volume when pruning the worst-case 26-drive inventory.
func BoundHeartbeat(h *Heartbeat) {
	if h.Telemetry == nil || h.Telemetry.Sync == nil || h.Telemetry.Inventory == nil {
		return
	}
	original := h.Telemetry.Inventory
	report := *original
	report.Volumes = append(report.Volumes[:0:0], original.Volumes...)
	h.Telemetry.Inventory = &report
	for {
		b, _ := json.Marshal(h)
		inventory, _ := json.Marshal(report)
		if len(b) <= HeartbeatLimit(h.Schema) && len(inventory) <= machineinfo.MaxBytes {
			return
		}
		if len(report.Volumes) > 1 || len(report.Volumes) == 1 && report.Volumes[0].Unit != h.Telemetry.Sync.SpoolVolume {
			remove := len(report.Volumes) - 1
			if report.Volumes[remove].Unit == h.Telemetry.Sync.SpoolVolume {
				remove = 0
				if report.Volumes[remove].Unit == h.Telemetry.Sync.SpoolVolume {
					remove = 1
				}
			}
			if remove >= len(report.Volumes) {
				return
			}
			report.Volumes = append(report.Volumes[:remove], report.Volumes[remove+1:]...)
		} else if report.Processor != nil {
			report.Processor = nil
		} else if report.OS != nil {
			report.OS = nil
		} else {
			return
		}
	}
}
