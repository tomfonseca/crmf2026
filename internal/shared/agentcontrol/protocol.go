// Package agentcontrol defines negotiated machine configuration v1.
// Server time is control-plane PostgreSQL time, NOT an ERP business clock.
package agentcontrol

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

var ErrInvalid = errors.New("device operational message invalid; preserve original identity and state")

// Legacy v1 is observation-only. Extended policy may authorize delta capture
// after explicit delta-sync-v1 negotiation; commands/connectors stay disabled.
type Config struct {
	Schema int `json:"schema_version"`
	rawprotocol.Identity
	Version            string    `json:"config_version"`
	ServerTime         time.Time `json:"server_time"`
	SessionExpires     time.Time `json:"session_expires_at"`
	HotInterval        *int      `json:"hot_interval_seconds"`
	HistoryFrom        *string   `json:"history_from,omitempty"`
	Realtime           *bool     `json:"realtime,omitempty"`
	HeartbeatInterval  int       `json:"heartbeat_interval_seconds"`
	CaptureAuthorized  bool      `json:"capture_authorized"`
	ConnectorAvailable bool      `json:"connector_available"`
	Commands           []string  `json:"commands"`
}
type Heartbeat struct {
	Schema       int        `json:"schema_version"`
	AgentVersion string     `json:"agent_version"`
	Arch         string     `json:"arch"`
	Telemetry    *Telemetry `json:"telemetry,omitempty"`
}

func (h Heartbeat) Valid() bool {
	if h.Schema >= 4 && h.Schema <= 5 {
		b, e := json.Marshal(h)
		if e != nil || len(b) > HeartbeatLimit(h.Schema) || !validSyncVersion(h.Telemetry, h.Schema) {
			return false
		}
	}
	return (h.Schema == 1 && h.Telemetry == nil || h.Schema == 2 && h.Telemetry != nil && h.Telemetry.Inventory == nil && h.Telemetry.Sync == nil && h.Telemetry.Valid() || h.Schema == 3 && h.Telemetry != nil && h.Telemetry.Inventory != nil && h.Telemetry.Sync == nil && h.Telemetry.Valid() || (h.Schema == 4 || h.Schema == 5) && h.Telemetry != nil && h.Telemetry.Inventory != nil && h.Telemetry.Sync != nil && h.Telemetry.Valid()) && (h.Arch == "amd64" || h.Arch == "386") && buildVersion(h.AgentVersion)
}

var numericBuild = regexp.MustCompile(`^(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})$`)

func buildVersion(v string) bool {
	if v == "dev" {
		return true
	}
	if !numericBuild.MatchString(v) {
		return false
	}
	for _, part := range strings.Split(v, ".") {
		n, e := strconv.Atoi(part)
		if e != nil || n > 65535 {
			return false
		}
	}
	return true
}

// Digest excludes changing clock/session times, includes exact identity and all
// stable v1 policy. It is a change detector, NOT a connector signature or fence.
func (c Config) Digest() string {
	interval := "unknown"
	if c.HotInterval != nil {
		interval = strconv.Itoa(*c.HotInterval)
	}
	b := []byte("CRMF/device-observation-config/v1\x00" + c.DeviceID.String() + "\x00" + c.TenantID.String() + "\x00" + c.StoreID.String() + "\x00" + interval + "\x0060\x00capture=false\x00connector=false\x00commands=[]")
	// Preserve the legacy digest exactly when both optional fields are absent.
	if c.HistoryFrom != nil {
		b = append(b, []byte("\x00history_from="+*c.HistoryFrom)...)
	}
	if c.Realtime != nil {
		b = append(b, []byte("\x00realtime="+strconv.FormatBool(*c.Realtime))...)
	}
	// Preserve every observation-only digest, including effective-policy-v1.
	// Capture authority must change the digest independently of plan fields.
	if c.CaptureAuthorized {
		b = append(b, []byte("\x00delta-sync-v1:capture=true")...)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
func (c Config) Valid() bool {
	if c.HistoryFrom != nil {
		date, e := time.Parse(time.DateOnly, *c.HistoryFrom)
		if e != nil || date.Format(time.DateOnly) != *c.HistoryFrom {
			return false
		}
	}
	return c.Schema == 1 && c.Identity.Valid() && !c.ServerTime.IsZero() && !c.SessionExpires.IsZero() && c.ServerTime.Location() == time.UTC && c.SessionExpires.Location() == time.UTC && c.SessionExpires.After(c.ServerTime) && c.SessionExpires.Sub(c.ServerTime) <= 15*time.Minute && (c.HotInterval == nil || *c.HotInterval > 0 && *c.HotInterval <= 2147483647) && c.HeartbeatInterval == 60 && (!c.CaptureAuthorized || c.HistoryFrom != nil && c.Realtime != nil && c.HotInterval != nil) && !c.ConnectorAvailable && c.Commands != nil && len(c.Commands) == 0 && c.Version == c.Digest()
}
func object(data []byte, keys ...string) (map[string]json.RawMessage, error) {
	return objectOptional(data, nil, keys...)
}
func objectOptional(data []byte, optional []string, keys ...string) (map[string]json.RawMessage, error) {
	if len(data) > 8192 {
		return nil, ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(data))
	t, e := d.Token()
	if e != nil || t != json.Delim('{') {
		return nil, ErrInvalid
	}
	m := map[string]json.RawMessage{}
	for d.More() {
		t, e = d.Token()
		k, ok := t.(string)
		if e != nil || !ok {
			return nil, ErrInvalid
		}
		allowed := slices.Contains(keys, k) || slices.Contains(optional, k)
		if _, duplicate := m[k]; duplicate || !allowed {
			return nil, ErrInvalid
		}
		var value json.RawMessage
		if d.Decode(&value) != nil {
			return nil, ErrInvalid
		}
		m[k] = value
	}
	t, e = d.Token()
	if e != nil || t != json.Delim('}') {
		return nil, ErrInvalid
	}
	for _, key := range keys {
		if _, present := m[key]; !present {
			return nil, ErrInvalid
		}
	}
	if _, e = d.Token(); e != io.EOF {
		return nil, ErrInvalid
	}
	return m, nil
}
func DecodeConfig(data []byte) (Config, error) {
	var zero Config
	if len(data) > 4096 {
		return zero, ErrInvalid
	}
	m, e := objectOptional(data, []string{"history_from", "realtime"}, "schema_version", "device_id", "tenant_id", "store_id", "config_version", "server_time", "session_expires_at", "hot_interval_seconds", "heartbeat_interval_seconds", "capture_authorized", "connector_available", "commands")
	if e != nil {
		return zero, ErrInvalid
	}
	for k, v := range m {
		if k != "hot_interval_seconds" && k != "history_from" && k != "realtime" && bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return zero, ErrInvalid
		}
	}
	for _, k := range []string{"device_id", "tenant_id", "store_id"} {
		var s string
		if json.Unmarshal(m[k], &s) != nil {
			return zero, ErrInvalid
		}
		id, e := uuid.Parse(s)
		if e != nil || id == uuid.Nil || id.String() != s {
			return zero, ErrInvalid
		}
	}
	for _, k := range []string{"server_time", "session_expires_at"} {
		var s string
		if json.Unmarshal(m[k], &s) != nil {
			return zero, ErrInvalid
		}
		stamp, e := time.Parse(time.RFC3339Nano, s)
		if e != nil || stamp.Location() != time.UTC || stamp.Format(time.RFC3339Nano) != s {
			return zero, ErrInvalid
		}
	}
	var c Config
	if json.Unmarshal(data, &c) != nil || !c.Valid() {
		return zero, ErrInvalid
	}
	return c, nil
}
func DecodeHeartbeat(data []byte) (Heartbeat, error) {
	var h Heartbeat
	if len(data) > 8192 || json.Unmarshal(data, &h) != nil || len(data) > HeartbeatLimit(h.Schema) {
		return Heartbeat{}, ErrInvalid
	}
	keys := []string{"schema_version", "agent_version", "arch"}
	if h.Schema >= 2 && h.Schema <= 5 {
		keys = append(keys, "telemetry")
	}
	m, e := object(data, keys...)
	if e != nil {
		return h, ErrInvalid
	}
	for _, v := range m {
		if bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return Heartbeat{}, ErrInvalid
		}
	}
	if h.Schema >= 2 && h.Schema <= 5 {
		var e error
		h.Telemetry, e = decodeTelemetrySchema(m["telemetry"], h.Schema >= 3, h.Schema >= 4)
		if e != nil {
			return Heartbeat{}, ErrInvalid
		}
	}
	if !h.Valid() {
		return Heartbeat{}, ErrInvalid
	}
	return h, nil
}
