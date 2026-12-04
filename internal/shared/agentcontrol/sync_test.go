package agentcontrol

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/shared/machineinfo"
)

func syncHeartbeat() Heartbeat {
	return Heartbeat{Schema: 4, AgentVersion: "65535.65535.65535", Arch: "amd64", Telemetry: &Telemetry{Inventory: &machineinfo.Report{Schema: 1}, Sync: &SyncTelemetry{IntervalSeconds: 30, Mode: "idle", Cycles: ""}}}
}
func TestHeartbeatSyncVersionAndExact(t *testing.T) {
	for _, mode := range []string{"delta", "initial", "repair", "idle", "blocked"} {
		h := syncHeartbeat()
		h.Telemetry.Sync.Mode = mode
		data, _ := json.Marshal(h)
		if _, e := DecodeHeartbeat(data); e != nil {
			t.Fatalf("%s: %v", mode, e)
		}
	}
	h := syncHeartbeat()
	good, _ := json.Marshal(h)
	for _, bad := range []string{
		strings.Replace(string(good), `"mode":"idle"`, `"mode":"unknown"`, 1),
		strings.Replace(string(good), `"cycles":""`, `"cycles":"`+strings.Repeat("a", 41)+`"`, 1),
		strings.Replace(string(good), `"cycles":""`, `"cycles":"x"`, 1),
		strings.Replace(string(good), `"cycles":""`, `"cycles":"","data_through":null`, 1),
		strings.Replace(string(good), `"cycles":""`, `"cycles":"","data_through":""`, 1),
		strings.Replace(string(good), `"cycles":""`, `"cycles":"","secret":"no"`, 1),
		strings.Replace(string(good), `"cycles":""`, `"cycles":"","cycles":""`, 1),
		strings.Replace(string(good), `"cycles":""`, `"cycles":"","hour_check":{"state":"ok","hour":"2026-04-01T10:00:00Z","sql":"no"}`, 1),
		strings.Replace(string(good), `"cycles":""`, `"cycles":"","history":{"months_target":12,"months_done":7,"percent":101}`, 1),
	} {
		if _, e := DecodeHeartbeat([]byte(bad)); e == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	for _, v := range []int{1, 2, 3} {
		h := Heartbeat{Schema: v, AgentVersion: "dev", Arch: "386"}
		if v >= 2 {
			h.Telemetry = &Telemetry{}
		}
		if v == 3 {
			h.Telemetry.Inventory = &machineinfo.Report{Schema: 1}
		}
		data, _ := json.Marshal(h)
		if _, e := DecodeHeartbeat(data); e != nil || !h.Valid() {
			t.Fatalf("legacy %d: %v", v, e)
		}
		if v >= 2 {
			h.Telemetry.Sync = syncHeartbeat().Telemetry.Sync
			data, _ = json.Marshal(h)
			if h.Valid() {
				t.Fatal("legacy sync")
			}
			if _, e := DecodeHeartbeat(data); e == nil {
				t.Fatal("legacy decoded sync")
			}
		}
	}
	h = syncHeartbeat()
	h.Telemetry.Inventory = nil
	if h.Valid() {
		t.Fatal("inventory optional")
	}
	h = syncHeartbeat()
	h.Telemetry.Sync = nil
	if h.Valid() {
		t.Fatal("sync optional")
	}
}
func TestSyncHistoryPercentIsNotMonthsRatio(t *testing.T) {
	h := syncHeartbeat()
	h.Telemetry.Sync.History = &SyncHistory{MonthsTarget: 12, MonthsDone: 7, Percent: 62}
	data, _ := json.Marshal(h)
	if _, e := DecodeHeartbeat(data); e != nil {
		t.Fatal(e)
	}
}
func TestSyncWorstCaseBoundedHeartbeat(t *testing.T) {
	h := syncHeartbeat()
	s := h.Telemetry.Sync
	ms := int64(9007199254740991)
	s.LastCycleMS = &ms
	s.Mode = "blocked"
	s.Cycles = strings.Repeat("r", 40)
	s.IntervalSeconds = 2147483647
	s.LastCycleAt = "2100-12-31T23:59:59.999999999-03:00"
	s.NextCycleAt = s.LastCycleAt
	s.DataThrough = s.LastCycleAt
	s.ERPLastReadAt = s.LastCycleAt
	s.HourCheck = &HourCheck{State: "repairing", Hour: "2100-12-31T23:00:00-03:00"}
	s.SpoolVolume = "Z:"
	s.History = &SyncHistory{MonthsTarget: 1200, MonthsDone: 1199, Percent: 99}
	r := h.Telemetry.Inventory
	memory := machineinfo.MaxInteger
	cores := 4096
	model := strings.Repeat("&", 100)
	r.MemoryBytes = &memory
	r.OS = &machineinfo.OperatingSystem{Name: strings.Repeat("&", 100), Version: strings.Repeat("&", 64), Architecture: "amd64"}
	r.Processor = &machineinfo.Processor{Model: &model, PhysicalCores: &cores, LogicalProcessors: 4096}
	for unit := 'A'; unit <= 'Z'; unit++ {
		r.Volumes = append(r.Volumes, machineinfo.Volume{Unit: string(unit) + ":", Total: memory, Used: memory, Free: 0})
	}
	win, up := "65535.65535.4294967295", "65535.65535.65535"
	h.Telemetry.WindowsVersion = &win
	h.Telemetry.UpdaterVersion = &up
	h.Telemetry.Disk = &DiskUsage{Total: memory, Free: memory, Available: memory}
	h.Telemetry.Spool = &SpoolUsage{TotalBytes: 64 << 20, ArtifactBytes: 64 << 20, Lots: 128, Ready: 128, RawReceived: 128}
	raw, _ := json.Marshal(h)
	if len(raw) <= 4096 {
		t.Fatal("fixture not worst case")
	}
	BoundHeartbeat(&h)
	sb, _ := json.Marshal(s)
	tb, _ := json.Marshal(h.Telemetry)
	hb, _ := json.Marshal(h)
	if len(sb) > 1024 || len(tb) > 4096 || len(hb) > 4096 || !h.Valid() {
		t.Fatalf("sync=%d telemetry=%d heartbeat=%d valid=%v", len(sb), len(tb), len(hb), h.Valid())
	}
	if _, e := DecodeHeartbeat(hb); e != nil {
		t.Fatal(e)
	}
	found := false
	for _, v := range h.Telemetry.Inventory.Volumes {
		found = found || v.Unit == s.SpoolVolume
	}
	if !found || len(r.Volumes) != 26 {
		t.Fatal("lost spool volume or mutated sample")
	}
}
