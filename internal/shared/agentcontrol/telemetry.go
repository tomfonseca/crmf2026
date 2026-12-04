package agentcontrol

import (
	"bytes"
	"encoding/json"
	"regexp"

	"github.com/crmf/crmf/internal/shared/machineinfo"
)

// Telemetry is untrusted presence metadata, never an updater health proof or
// capture/admission authority. Null means not measured; zero means measured zero.
type Telemetry struct {
	Sync             *SyncTelemetry      `json:"sync,omitempty"`
	Inventory        *machineinfo.Report `json:"inventory,omitempty"`
	WindowsVersion   *string             `json:"windows_version"`
	UpdaterVersion   *string             `json:"updater_version"`
	ConnectorVersion *string             `json:"connector_version"`
	ERPVersion       *string             `json:"erp_version"`
	DBReachable      *bool               `json:"db_reachable"`
	// No stream status contract/collector yet: only null is accepted in v2.
	Streams *bool       `json:"streams"`
	Disk    *DiskUsage  `json:"disk"`
	Spool   *SpoolUsage `json:"spool"`
}
type DiskUsage struct {
	Total     int64 `json:"total_bytes"`
	Free      int64 `json:"free_bytes"`
	Available int64 `json:"available_bytes"`
}
type SpoolUsage struct {
	TotalBytes    int64 `json:"total_bytes"`
	ArtifactBytes int64 `json:"artifact_bytes"`
	Lots          int   `json:"lots"`
	Reading       int   `json:"reading"`
	Ready         int   `json:"ready"`
	Abandoned     int   `json:"abandoned"`
	Prepared      int   `json:"prepared"`
	Uncertain     int   `json:"uncertain"`
	RawReceived   int   `json:"raw_received"`
}

var windowsBuild = regexp.MustCompile(`^(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,9})$`)

func (t Telemetry) Valid() bool {
	if t.Sync != nil && !t.Sync.Valid() {
		return false
	}
	if t.Inventory != nil && !t.Inventory.Valid() {
		return false
	}
	if t.WindowsVersion != nil && !windowsBuild.MatchString(*t.WindowsVersion) || t.UpdaterVersion != nil && !buildVersion(*t.UpdaterVersion) || t.ConnectorVersion != nil || t.ERPVersion != nil || t.DBReachable != nil || t.Streams != nil {
		return false
	}
	if d := t.Disk; d != nil && (d.Total < 0 || d.Total > 9007199254740991 || d.Free < 0 || d.Free > d.Total || d.Available < 0 || d.Available > d.Free) {
		return false
	}
	if s := t.Spool; s != nil {
		for _, n := range []int{s.Lots, s.Reading, s.Ready, s.Abandoned, s.Prepared, s.Uncertain, s.RawReceived} {
			if n < 0 || n > 128 {
				return false
			}
		}
		if s.TotalBytes < 0 || s.TotalBytes > 64<<20 || s.ArtifactBytes < 0 || s.ArtifactBytes > s.TotalBytes || s.Lots != s.Reading+s.Ready+s.Abandoned || s.Prepared+s.Uncertain+s.RawReceived > s.Ready {
			return false
		}
	}
	return true
}
func decodeTelemetry(data []byte) (*Telemetry, error) { return decodeTelemetryVersion(data, false) }
func decodeTelemetryVersion(data []byte, inventory bool) (*Telemetry, error) {
	return decodeTelemetrySchema(data, inventory, false)
}
func decodeTelemetrySchema(data []byte, inventory, sync bool) (*Telemetry, error) {
	keys := []string{"windows_version", "updater_version", "connector_version", "erp_version", "db_reachable", "streams", "disk", "spool"}
	if inventory {
		keys = append(keys, "inventory")
	}
	if sync {
		keys = append(keys, "sync")
	}
	if _, e := object(data, keys...); e != nil {
		return nil, ErrInvalid
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(data, &fields)
	if inventory {
		if _, e := machineinfo.Decode(fields["inventory"]); e != nil {
			return nil, ErrInvalid
		}
	}
	for name, keys := range map[string][]string{"disk": {"total_bytes", "free_bytes", "available_bytes"}, "spool": {"total_bytes", "artifact_bytes", "lots", "reading", "ready", "abandoned", "prepared", "uncertain", "raw_received"}} {
		raw := fields[name]
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			continue
		}
		m, e := object(raw, keys...)
		if e != nil {
			return nil, ErrInvalid
		}
		for _, v := range m {
			if bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
				return nil, ErrInvalid
			}
		}
	}
	if sync {
		if _, e := decodeSync(fields["sync"]); e != nil {
			return nil, ErrInvalid
		}
	}
	var t Telemetry
	if json.Unmarshal(data, &t) != nil || !t.Valid() {
		return nil, ErrInvalid
	}
	return &t, nil
}
