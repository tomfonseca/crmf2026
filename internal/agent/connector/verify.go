// Package connector verifies an inert, signed envelope for the exact reviewed
// local candidate subset. Verification never executes SQL or authorizes capture.
package connector

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

var ErrConnector = errors.New("connector unconfirmed; preserve original configuration and bytes; no execution or automatic replacement")

const MaxDescriptorBytes = 4096
const (
	profileID    = "linxbig-sold-subset/v1"
	profileBytes = 3506
	profileSHA   = "f1be2377d17a82d4c2631615583852b46b9c3990e5d33d4ed9472ae8d54049fe"
	firstBytes   = 270
	firstSHA     = "c190bea4fa0c1e7ba22966a486cb1adbc82d7af327ff66c5a257697419e106ae"
	nextBytes    = 330
	nextSHA      = "74355a730ca1036e3a5531758abad16fae72f9619d8c90a7c16b0aef02675003"
)

// Selection is REQUIRED caller authority, never learned from the untrusted body.
// Pin/version must come from live authenticated configuration; MinimumVersion
// from the ORIGINAL durable authority (explicit 0.0.0 only for approved initial
// admission). This library provides neither discovery nor a durable highwater.
type Selection struct {
	Version          string
	DescriptorSHA256 string
	MinimumVersion   string
}
type Descriptor struct {
	Schema             int    `json:"schema_version"`
	ERP                string `json:"erp"`
	Profile            string `json:"profile"`
	Version            string `json:"version"`
	MinAgentVersion    string `json:"minimum_agent_version"`
	ProfileBytes       int64  `json:"profile_bytes"`
	ProfileSHA256      string `json:"profile_sha256"`
	FirstBytes         int64  `json:"first_sql_bytes"`
	FirstSHA256        string `json:"first_sql_sha256"`
	NextBytes          int64  `json:"next_sql_bytes"`
	NextSHA256         string `json:"next_sql_sha256"`
	RuntimeEnabled     bool   `json:"runtime_enabled"`
	WireApproved       bool   `json:"parquet_wire_approved"`
	CoverageAuthorized bool   `json:"coverage_or_deletion_authority"`
	Signature          string `json:"signature"`
}

func version(s string) ([3]int, bool) {
	var v [3]int
	if len(s) > 17 {
		return v, false
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, e := strconv.Atoi(p)
		if e != nil || n < 0 || n > 65535 || strconv.Itoa(n) != p {
			return [3]int{}, false
		}
		v[i] = n
	}
	return v, true
}
func atLeast(a, b string) bool {
	x, ok := version(a)
	if !ok {
		return false
	}
	y, ok := version(b)
	if !ok {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return true
}
func digest(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
func message(d Descriptor) []byte {
	return []byte(fmt.Sprintf("CRMF/connector-candidate/v1\x00%d\n%s\n%s\n%s\n%s\n%d\n%s\n%d\n%s\n%d\n%s\n%t\n%t\n%t\n", d.Schema, d.ERP, d.Profile, d.Version, d.MinAgentVersion, d.ProfileBytes, d.ProfileSHA256, d.FirstBytes, d.FirstSHA256, d.NextBytes, d.NextSHA256, d.RuntimeEnabled, d.WireApproved, d.CoverageAuthorized))
}

// VerifyDescriptor authenticates exact descriptor bytes and compatibility BEFORE
// reading any payload. Public MUST be the embedded release root, not a device key
// or a key supplied by config/envelope. Empty/wrong roots refuse. It authenticates
// metadata only, not payload integrity, freshness, installation or execution.
func VerifyDescriptor(raw []byte, public ed25519.PublicKey, selected Selection, agentVersion string) (Descriptor, error) {
	var zero Descriptor
	if len(raw) == 0 || len(raw) > MaxDescriptorBytes || len(public) != ed25519.PublicKeySize || digest(raw) != selected.DescriptorSHA256 || !atLeast(selected.Version, selected.MinimumVersion) {
		return zero, ErrConnector
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	token, e := dec.Token()
	if e != nil || token != json.Delim('{') {
		return zero, ErrConnector
	}
	seen := map[string]bool{}
	for dec.More() {
		token, e = dec.Token()
		key, ok := token.(string)
		if e != nil || !ok || seen[key] {
			return zero, ErrConnector
		}
		switch key {
		case "schema_version", "erp", "profile", "version", "minimum_agent_version", "profile_bytes", "profile_sha256", "first_sql_bytes", "first_sql_sha256", "next_sql_bytes", "next_sql_sha256", "runtime_enabled", "parquet_wire_approved", "coverage_or_deletion_authority", "signature":
		default:
			return zero, ErrConnector
		}
		seen[key] = true
		var value json.RawMessage
		if dec.Decode(&value) != nil || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return zero, ErrConnector
		}
	}
	token, e = dec.Token()
	if e != nil || token != json.Delim('}') || len(seen) != 15 {
		return zero, ErrConnector
	}
	if _, e = dec.Token(); e != io.EOF {
		return zero, ErrConnector
	}
	var d Descriptor
	if json.Unmarshal(raw, &d) != nil || d.Schema != 1 || d.ERP != "linx_big" || d.Profile != profileID || d.Version != selected.Version || !atLeast(agentVersion, d.MinAgentVersion) || d.ProfileBytes != profileBytes || d.ProfileSHA256 != profileSHA || d.FirstBytes != firstBytes || d.FirstSHA256 != firstSHA || d.NextBytes != nextBytes || d.NextSHA256 != nextSHA || d.RuntimeEnabled || d.WireApproved || d.CoverageAuthorized {
		return zero, ErrConnector
	}
	sig, e := base64.RawURLEncoding.Strict().DecodeString(d.Signature)
	if e != nil || len(sig) != ed25519.SignatureSize || base64.RawURLEncoding.EncodeToString(sig) != d.Signature || !ed25519.Verify(public, message(d), sig) {
		return zero, ErrConnector
	}
	return d, nil
}

// Verified has no SQL/byte getter and cannot be fabricated by consumers. It is
// an inert verification result, NOT an executable connector or activation token.
type Verified struct {
	descriptor Descriptor
	sha        string
}
type Report struct {
	Version           string `json:"version"`
	DescriptorSHA256  string `json:"descriptor_sha256"`
	VerifiedOnly      bool   `json:"verified_only"`
	RuntimeEnabled    bool   `json:"runtime_enabled"`
	CaptureAuthorized bool   `json:"capture_authorized"`
}

func (v Verified) Report() Report {
	if v.sha == "" {
		return Report{}
	}
	return Report{Version: v.descriptor.Version, DescriptorSHA256: v.sha, VerifiedOnly: true}
}

// Verify checks each caller-owned reader once with an exact size+EOF bound.
// Caller owns Close and must confirm it before using/reporting results. Context
// cannot interrupt an arbitrary blocked/noncooperative reader. No retries/seek,
// directories/files/journal writes, downloads or executable SQL are involved.
func Verify(ctx context.Context, raw []byte, profile, first, next io.Reader, public ed25519.PublicKey, selected Selection, agentVersion string) (Verified, error) {
	var zero Verified
	if ctx == nil || ctx.Err() != nil {
		return zero, ErrConnector
	}
	d, e := VerifyDescriptor(raw, public, selected, agentVersion)
	if e != nil {
		return zero, ErrConnector
	}
	for _, p := range []struct {
		r    io.Reader
		size int64
		sha  string
	}{{profile, d.ProfileBytes, d.ProfileSHA256}, {first, d.FirstBytes, d.FirstSHA256}, {next, d.NextBytes, d.NextSHA256}} {
		if p.r == nil || ctx.Err() != nil {
			return zero, ErrConnector
		}
		h := sha256.New()
		n, e := io.Copy(h, io.LimitReader(p.r, p.size+1))
		if e != nil || n != p.size || hex.EncodeToString(h.Sum(nil)) != p.sha || ctx.Err() != nil {
			return zero, ErrConnector
		}
	}
	return Verified{descriptor: d, sha: selected.DescriptorSHA256}, nil
}
