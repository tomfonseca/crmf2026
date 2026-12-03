// Package installprotocol contains only the installer wire contracts. It has no
// filesystem, process, service, credential-custody or network authority.
package installprotocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/crmf/crmf/internal/shared/rawprotocol"
)

const PreflightProtocol = "installer-preflight/v1"

var ErrInvalid = errors.New("invalid installation protocol")

// Destination is a non-consuming, server-clock-bounded observation of a pending
// QG reservation, not permission to skip revalidation when pairing.
type Destination struct {
	Protocol string `json:"protocol"`
	rawprotocol.Identity
	NetworkName string    `json:"network_name"`
	StoreName   string    `json:"store_name"`
	DeviceName  string    `json:"device_name"`
	ERP         string    `json:"erp"`
	Timezone    string    `json:"timezone"`
	SourceStore int32     `json:"source_store"`
	HotInterval int32     `json:"hot_interval_seconds"`
	ServerTime  time.Time `json:"server_time"`
	ExpiresAt   time.Time `json:"expires_at"`
}

func label(s string) bool {
	return s != "" && len(s) <= 400 && utf8.ValidString(s) && strings.TrimSpace(s) == s && !strings.ContainsFunc(s, unicode.IsControl)
}
func (d Destination) Valid() bool {
	return d.Protocol == PreflightProtocol && d.Identity.Valid() && label(d.NetworkName) && label(d.StoreName) && label(d.DeviceName) && d.ERP == "linx_big" && d.Timezone == "America/Sao_Paulo" && d.SourceStore > 0 && d.HotInterval >= 60 && d.HotInterval <= 86400 && !d.ServerTime.IsZero() && d.ServerTime.Location() == time.UTC && d.ExpiresAt.Location() == time.UTC && d.ExpiresAt.After(d.ServerTime) && d.ExpiresAt.Sub(d.ServerTime) <= 73*time.Hour
}

// DecodeObject accepts field order/whitespace variation, but rejects duplicate,
// aliased, unknown, missing and null fields and trailing JSON. Network inputs
// must never rely on encoding/json's case folding or last-value-wins behavior.
func DecodeObject(raw []byte, target any, maximum int) error {
	if len(raw) == 0 || len(raw) > maximum {
		return ErrInvalid
	}
	expectedRaw, e := json.Marshal(target)
	if e != nil {
		return ErrInvalid
	}
	var expected map[string]json.RawMessage
	if json.Unmarshal(expectedRaw, &expected) != nil || len(expected) == 0 {
		return ErrInvalid
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	token, e := dec.Token()
	if e != nil || token != json.Delim('{') {
		return ErrInvalid
	}
	seen := make(map[string]bool, len(expected))
	for dec.More() {
		key, e := dec.Token()
		if e != nil {
			return ErrInvalid
		}
		name, ok := key.(string)
		if !ok || seen[name] || expected[name] == nil {
			return ErrInvalid
		}
		seen[name] = true
		var value json.RawMessage
		if dec.Decode(&value) != nil || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return ErrInvalid
		}
	}
	token, e = dec.Token()
	if e != nil || token != json.Delim('}') || len(seen) != len(expected) {
		return ErrInvalid
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		return ErrInvalid
	}
	if json.Unmarshal(raw, target) != nil {
		return ErrInvalid
	}
	return nil
}
func DecodeDestination(raw []byte) (Destination, error) {
	var d Destination
	if DecodeObject(raw, &d, 4096) != nil || !d.Valid() {
		return Destination{}, ErrInvalid
	}
	return d, nil
}
