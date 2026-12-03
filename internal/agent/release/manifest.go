// Package release validates release admission. Verification is NOT installation,
// health confirmation, state compatibility or rollback authority.
package release

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

const MaxArtifactBytes int64 = 192 << 20

var ErrRelease = errors.New("release unconfirmed; preserve current binaries and installation state")

type Manifest struct {
	Schema             int    `json:"schema_version"`
	Component          string `json:"component"`
	Version            string `json:"version"`
	Architecture       string `json:"architecture"`
	Size               int64  `json:"size_bytes"`
	SHA256             string `json:"sha256"`
	MinSpoolSchema     int    `json:"minimum_spool_schema"`
	MaxSpoolSchema     int    `json:"maximum_spool_schema,omitempty"`
	ManagedStateSchema int    `json:"managed_state_schema,omitempty"`
	Signature          string `json:"signature"`
}

func version(s string) ([3]int, bool) {
	var out [3]int
	if !regexp.MustCompile(`^(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})$`).MatchString(s) {
		return out, false
	}
	for i, p := range strings.Split(s, ".") {
		out[i], _ = strconv.Atoi(p)
		if out[i] > 65535 {
			return out, false
		}
	}
	return out, true
}
func newer(target, current string) bool {
	a, ok := version(target)
	if !ok {
		return false
	}
	b, ok := version(current)
	if !ok {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}
func message(m Manifest) []byte {
	if m.Schema == 2 {
		return []byte(fmt.Sprintf("CRMF/release-admission/v2\x00%d\n%s\n%s\n%s\n%d\n%s\n%d\n%d\n%d\n", m.Schema, m.Component, m.Version, m.Architecture, m.Size, m.SHA256, m.MinSpoolSchema, m.MaxSpoolSchema, m.ManagedStateSchema))
	}
	return []byte(fmt.Sprintf("CRMF/release-admission/v1\x00%d\n%s\n%s\n%s\n%d\n%s\n%d\n", m.Schema, m.Component, m.Version, m.Architecture, m.Size, m.SHA256, m.MinSpoolSchema))
}
func Decode(data []byte) (Manifest, error) {
	var zero Manifest
	if len(data) > 4096 {
		return zero, ErrRelease
	}
	d := json.NewDecoder(bytes.NewReader(data))
	t, e := d.Token()
	if e != nil || t != json.Delim('{') {
		return zero, ErrRelease
	}
	seen := map[string]bool{}
	for d.More() {
		t, e = d.Token()
		key, ok := t.(string)
		if e != nil || !ok || seen[key] {
			return zero, ErrRelease
		}
		switch key {
		case "schema_version", "component", "version", "architecture", "size_bytes", "sha256", "minimum_spool_schema", "maximum_spool_schema", "managed_state_schema", "signature":
		default:
			return zero, ErrRelease
		}
		seen[key] = true
		var v json.RawMessage
		if d.Decode(&v) != nil || bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return zero, ErrRelease
		}
	}
	t, e = d.Token()
	if e != nil || t != json.Delim('}') {
		return zero, ErrRelease
	}
	if _, e = d.Token(); e != io.EOF {
		return zero, ErrRelease
	}
	var m Manifest
	if json.Unmarshal(data, &m) != nil || (m.Schema != 1 && m.Schema != 2) || (m.Component != "agent" && m.Component != "updater" && m.Component != "installer") || (m.Architecture != "amd64" && m.Architecture != "386") || m.Size < 1 || m.Size > MaxArtifactBytes || m.MinSpoolSchema != 3 {
		return zero, ErrRelease
	}
	if m.Schema == 1 && (len(seen) != 8 || seen["maximum_spool_schema"] || seen["managed_state_schema"]) || m.Schema == 2 && (len(seen) != 10 || m.MaxSpoolSchema != 3 || m.ManagedStateSchema != 1) {
		return zero, ErrRelease
	}
	if _, ok := version(m.Version); !ok {
		return zero, ErrRelease
	}
	hash, e := hex.DecodeString(m.SHA256)
	if e != nil || len(hash) != 32 || hex.EncodeToString(hash) != m.SHA256 {
		return zero, ErrRelease
	}
	return m, nil
}

// VerifyDescriptor authenticates metadata BEFORE allocating storage or reading a
// body. It does NOT verify payload bytes, Authenticode or authorize execution.
func VerifyDescriptor(data []byte, public ed25519.PublicKey, current, component, architecture string) (Manifest, error) {
	var zero Manifest
	m, e := Decode(data)
	if e != nil || len(public) != ed25519.PublicKeySize || !newer(m.Version, current) || m.Component != component || m.Architecture != architecture {
		return zero, ErrRelease
	}
	signature, e := base64.RawURLEncoding.Strict().DecodeString(m.Signature)
	if e != nil || len(signature) != 64 || base64.RawURLEncoding.EncodeToString(signature) != m.Signature || !ed25519.Verify(public, message(m), signature) {
		return zero, ErrRelease
	}
	return m, nil
}

// Verify additionally checks exact bounded payload size/hash. No URL/root override.
func Verify(data []byte, artifact io.Reader, public ed25519.PublicKey, current, component, architecture string) (Manifest, error) {
	var zero Manifest
	m, e := VerifyDescriptor(data, public, current, component, architecture)
	if e != nil || artifact == nil {
		return zero, ErrRelease
	}
	h := sha256.New()
	n, e := io.Copy(h, io.LimitReader(artifact, m.Size+1))
	if e != nil || n != m.Size || hex.EncodeToString(h.Sum(nil)) != m.SHA256 {
		return zero, ErrRelease
	}
	return m, nil
}
