package connector

import (
	"testing"
)

// Ephemeral test key, never a production/build root or device identity. Fuzzing
// parser/authenticator with a matching external pin still must not accept junk.
func FuzzDescriptor(f *testing.F) {
	original := candidate(f)
	public := original.pub
	for _, b := range [][]byte{original.raw, nil, []byte(`{}`), []byte(`null`), []byte(`[]`), []byte(`{"schema_version":1,"schema_version":1}`), []byte(`{"signature":null}`)} {
		f.Add(b)
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > MaxDescriptorBytes+1 {
			return
		}
		selected := Selection{Version: "2026.11.1", DescriptorSHA256: digest(raw), MinimumVersion: "2026.11.0"}
		got, e := VerifyDescriptor(raw, public, selected, "1.2.3")
		if e != nil && (e != ErrConnector || got != (Descriptor{})) {
			t.Fatal("parser failure leaked partial metadata")
		}
		if e == nil && (got.Version != selected.Version || got.RuntimeEnabled || got.WireApproved || got.CoverageAuthorized) {
			t.Fatal("unsafe descriptor")
		}
	})
}
