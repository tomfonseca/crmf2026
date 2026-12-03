// Frozen test fixture: Config/Valid/Digest/DecodeConfig/object copied from
// cee1340:internal/shared/agentcontrol/protocol.go. Do not modernize this decoder.
// Only heartbeat declarations and their unused imports were removed.
// Package agentcontrol defines observation-only machine configuration v1.
// Server time is control-plane PostgreSQL time, NOT an ERP business clock.
package testlegacyconfig

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"time"

	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

var ErrInvalid = errors.New("device operational message invalid; preserve original identity and state")

// V1 cannot authorize extraction, commands, connector installation or deletion.
// Supporting such operations needs an explicitly verified, versioned contract.
type Config struct {
	Schema int `json:"schema_version"`
	rawprotocol.Identity
	Version            string    `json:"config_version"`
	ServerTime         time.Time `json:"server_time"`
	SessionExpires     time.Time `json:"session_expires_at"`
	HotInterval        *int      `json:"hot_interval_seconds"`
	HeartbeatInterval  int       `json:"heartbeat_interval_seconds"`
	CaptureAuthorized  bool      `json:"capture_authorized"`
	ConnectorAvailable bool      `json:"connector_available"`
	Commands           []string  `json:"commands"`
}

// Digest excludes changing clock/session times, includes exact identity and all
// stable v1 policy. It is a change detector, NOT a connector signature or fence.
func (c Config) Digest() string {
	interval := "unknown"
	if c.HotInterval != nil {
		interval = strconv.Itoa(*c.HotInterval)
	}
	b := []byte("CRMF/device-observation-config/v1\x00" + c.DeviceID.String() + "\x00" + c.TenantID.String() + "\x00" + c.StoreID.String() + "\x00" + interval + "\x0060\x00capture=false\x00connector=false\x00commands=[]")
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
func (c Config) Valid() bool {
	return c.Schema == 1 && c.Identity.Valid() && !c.ServerTime.IsZero() && !c.SessionExpires.IsZero() && c.ServerTime.Location() == time.UTC && c.SessionExpires.Location() == time.UTC && c.SessionExpires.After(c.ServerTime) && c.SessionExpires.Sub(c.ServerTime) <= 15*time.Minute && (c.HotInterval == nil || *c.HotInterval > 0 && *c.HotInterval <= 2147483647) && c.HeartbeatInterval == 60 && !c.CaptureAuthorized && !c.ConnectorAvailable && c.Commands != nil && len(c.Commands) == 0 && c.Version == c.Digest()
}
func object(data []byte, keys ...string) (map[string]json.RawMessage, error) {
	if len(data) > 4096 {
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
		allowed := false
		for _, key := range keys {
			if k == key {
				allowed = true
			}
		}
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
	if e != nil || t != json.Delim('}') || len(m) != len(keys) {
		return nil, ErrInvalid
	}
	if _, e = d.Token(); e != io.EOF {
		return nil, ErrInvalid
	}
	return m, nil
}
func DecodeConfig(data []byte) (Config, error) {
	var zero Config
	m, e := object(data, "schema_version", "device_id", "tenant_id", "store_id", "config_version", "server_time", "session_expires_at", "hot_interval_seconds", "heartbeat_interval_seconds", "capture_authorized", "connector_available", "commands")
	if e != nil {
		return zero, ErrInvalid
	}
	for k, v := range m {
		if k != "hot_interval_seconds" && bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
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
