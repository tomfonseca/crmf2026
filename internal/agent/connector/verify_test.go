package connector

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

type fixture struct {
	pub      ed25519.PublicKey
	priv     ed25519.PrivateKey
	d        Descriptor
	raw      []byte
	selected Selection
	payload  [3][]byte
}

func candidate(t testing.TB) fixture {
	t.Helper()
	pub, priv, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	f := fixture{pub: pub, priv: priv, d: Descriptor{Schema: 1, ERP: "linx_big", Profile: profileID, Version: "2026.11.1", MinAgentVersion: "1.2.3", ProfileBytes: profileBytes, ProfileSHA256: profileSHA, FirstBytes: firstBytes, FirstSHA256: firstSHA, NextBytes: nextBytes, NextSHA256: nextSHA}}
	for i, name := range []string{"profile.yaml", "first.sql", "next.sql"} {
		b, e := os.ReadFile("../../../connectors/linxbig/sold-subset/v1/" + name)
		if e != nil {
			t.Fatal(e)
		}
		f.payload[i] = b
	}
	f.sign()
	return f
}
func (f *fixture) sign() {
	f.d.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(f.priv, message(f.d)))
	f.raw, _ = json.Marshal(f.d)
	f.pin()
}
func (f *fixture) pin() {
	f.selected = Selection{Version: f.d.Version, DescriptorSHA256: digest(f.raw), MinimumVersion: "2026.11.0"}
}
func (f fixture) verify(ctx context.Context) (Verified, error) {
	return Verify(ctx, f.raw, bytes.NewReader(f.payload[0]), bytes.NewReader(f.payload[1]), bytes.NewReader(f.payload[2]), f.pub, f.selected, "1.2.3")
}
func TestExactCandidateOnlyVerificationNoActivation(t *testing.T) {
	f := candidate(t)
	got, e := f.verify(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	report := got.Report()
	if !report.VerifiedOnly || report.RuntimeEnabled || report.CaptureAuthorized || report.Version != f.d.Version || report.DescriptorSHA256 != digest(f.raw) {
		t.Fatal("verification inferred activation")
	}
	if (Verified{}).Report() != (Report{}) {
		t.Fatal("zero result fabricated verification")
	}
	// Equality is for explicit re-verification of the same authenticated pin, not
	// rollback permission or an initial-state fallback.
	f.selected.MinimumVersion = f.d.Version
	if _, e = f.verify(t.Context()); e != nil {
		t.Fatal(e)
	}
}

type forbiddenReader struct{ t *testing.T }

func (r forbiddenReader) Read([]byte) (int, error) {
	r.t.Fatal("payload read before descriptor acceptance")
	return 0, io.EOF
}
func TestMalformedForeignOrIncompatibleDescriptorNeverReadsPayload(t *testing.T) {
	for _, mode := range []string{"missing-root", "wrong-root", "unpinned", "missing-floor", "downgrade", "foreign-selection", "agent-too-old", "dev-build", "unknown-field", "case-alias", "duplicate", "null", "missing-false", "concatenated", "array", "oversize", "wrong-domain", "signature-padding", "unsupported-profile", "signed-arbitrary-sql", "signed-runtime-enabled", "signed-wire-approved", "signed-coverage", "version-substitution", "min-agent-substitution"} {
		t.Run(mode, func(t *testing.T) {
			f := candidate(t)
			agent := "1.2.3"
			switch mode {
			case "missing-root":
				f.pub = nil
			case "wrong-root":
				f.pub = make([]byte, ed25519.PublicKeySize)
			case "unpinned":
				f.selected.DescriptorSHA256 = ""
			case "missing-floor":
				f.selected.MinimumVersion = ""
			case "downgrade":
				f.selected.MinimumVersion = "2026.11.2"
			case "foreign-selection":
				f.selected.Version = "2026.11.2"
			case "agent-too-old":
				agent = "1.2.2"
			case "dev-build":
				agent = "dev"
			case "unknown-field":
				f.raw = append([]byte(`{"url":"https://untrusted.invalid/",`), f.raw[1:]...)
				f.pin()
			case "case-alias":
				f.raw = bytes.Replace(f.raw, []byte(`"erp":`), []byte(`"ERP":`), 1)
				f.pin()
			case "duplicate":
				f.raw = append([]byte(`{"schema_version":1,`), f.raw[1:]...)
				f.pin()
			case "null":
				f.raw = bytes.Replace(f.raw, []byte(`"runtime_enabled":false`), []byte(`"runtime_enabled":null`), 1)
				f.pin()
			case "missing-false":
				f.raw = bytes.Replace(f.raw, []byte(`"runtime_enabled":false,`), nil, 1)
				f.pin()
			case "concatenated":
				f.raw = append(f.raw, []byte(`{}`)...)
				f.pin()
			case "array":
				f.raw = []byte(`[]`)
				f.pin()
			case "oversize":
				f.raw = bytes.Repeat([]byte(" "), MaxDescriptorBytes+1)
				f.pin()
			case "wrong-domain":
				f.d.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(f.priv, bytes.Replace(message(f.d), []byte("CRMF/connector-candidate/v1"), []byte("CRMF/release-admission/v2"), 1)))
				f.raw, _ = json.Marshal(f.d)
				f.pin()
			case "signature-padding":
				f.d.Signature += "=="
				f.raw, _ = json.Marshal(f.d)
				f.pin()
			case "unsupported-profile":
				f.d.Profile = "linxbig-full/v1"
				f.sign()
			case "signed-arbitrary-sql":
				f.d.FirstSHA256 = digest([]byte("SELECT * FROM clientes"))
				f.sign()
			case "signed-runtime-enabled":
				f.d.RuntimeEnabled = true
				f.sign()
			case "signed-wire-approved":
				f.d.WireApproved = true
				f.sign()
			case "signed-coverage":
				f.d.CoverageAuthorized = true
				f.sign()
			case "version-substitution":
				f.d.Version = "2026.11.2"
				f.raw, _ = json.Marshal(f.d)
				f.pin()
			case "min-agent-substitution":
				f.d.MinAgentVersion = "1.2.2"
				f.raw, _ = json.Marshal(f.d)
				f.pin()
			}
			bad := forbiddenReader{t}
			got, e := Verify(t.Context(), f.raw, bad, bad, bad, f.pub, f.selected, agent)
			if e != ErrConnector || got != (Verified{}) {
				t.Fatal("invalid metadata accepted or partial result", e)
			}
		})
	}
}

type failReader struct{ body io.Reader }

func (r failReader) Read(b []byte) (int, error) {
	n, _ := r.body.Read(b)
	return n, errors.New("PRIVATE_INPUT_NOT_FOR_ERRORS")
}

type cancellingReader struct {
	r      io.Reader
	cancel context.CancelFunc
}

func (r cancellingReader) Read(b []byte) (int, error) { n, e := r.r.Read(b); r.cancel(); return n, e }
func TestPayloadExactBytesBoundsCancellationAndNoPartialResult(t *testing.T) {
	for i := range 3 {
		for _, mode := range []string{"truncated", "extra", "bit-flip", "crlf", "read-error", "cancel"} {
			t.Run(string(rune('0'+i))+"/"+mode, func(t *testing.T) {
				f := candidate(t)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				data := append([]byte(nil), f.payload[i]...)
				switch mode {
				case "truncated":
					data = data[:len(data)-1]
				case "extra":
					data = append(data, ' ')
				case "bit-flip":
					data[0] ^= 1
				case "crlf":
					data = bytes.ReplaceAll(data, []byte("\n"), []byte("\r\n"))
				}
				readers := [3]io.Reader{bytes.NewReader(f.payload[0]), bytes.NewReader(f.payload[1]), bytes.NewReader(f.payload[2])}
				readers[i] = bytes.NewReader(data)
				if mode == "read-error" {
					readers[i] = failReader{readers[i]}
				}
				if mode == "cancel" {
					readers[i] = cancellingReader{readers[i], cancel}
				}
				for j := i + 1; j < 3; j++ {
					readers[j] = forbiddenReader{t}
				}
				got, e := Verify(ctx, f.raw, readers[0], readers[1], readers[2], f.pub, f.selected, "1.2.3")
				if e != ErrConnector || got != (Verified{}) || strings.Contains(e.Error(), "PRIVATE_INPUT") {
					t.Fatal("payload failure yielded partial result or leak")
				}
			})
		}
	}
	f := candidate(t)
	for i := range 3 {
		readers := [3]io.Reader{bytes.NewReader(f.payload[0]), bytes.NewReader(f.payload[1]), bytes.NewReader(f.payload[2])}
		readers[i] = nil
		if got, e := Verify(t.Context(), f.raw, readers[0], readers[1], readers[2], f.pub, f.selected, "1.2.3"); e != ErrConnector || got != (Verified{}) {
			t.Fatal("nil payload accepted")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	bad := forbiddenReader{t}
	if got, e := Verify(ctx, f.raw, bad, bad, bad, f.pub, f.selected, "1.2.3"); e != ErrConnector || got != (Verified{}) {
		t.Fatal("cancelled verification")
	}
}
func TestVersionsCanonicalBoundedAndOrdered(t *testing.T) {
	for _, v := range []string{"dev", "1.2", "01.2.3", "1.2.3.4", "65536.0.0", "-1.0.0", "1.2.3+meta", "1.2.3\n", "١.2.3"} {
		if _, ok := version(v); ok {
			t.Fatal("noncanonical version")
		}
	}
	for _, p := range [][2]string{{"1.10.0", "1.9.99"}, {"65535.65535.65535", "0.0.0"}, {"1.2.3", "1.2.3"}} {
		if !atLeast(p[0], p[1]) {
			t.Fatal("numeric comparison")
		}
	}
}
