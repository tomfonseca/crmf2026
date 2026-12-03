package release

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
)

func fixture(t *testing.T) ([]byte, []byte, ed25519.PublicKey) {
	t.Helper()
	public, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	defer clear(key)
	body := []byte("synthetic artifact; not an executable")
	digest := sha256.Sum256(body)
	m := Manifest{Schema: 1, Component: "agent", Version: "1.2.3", Architecture: "amd64", Size: int64(len(body)), SHA256: hex.EncodeToString(digest[:]), MinSpoolSchema: 3}
	m.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, message(m)))
	b, _ := json.Marshal(m)
	return b, body, public
}
func TestSignedBoundedReleaseAdmission(t *testing.T) {
	descriptor, body, root := fixture(t)
	if _, e := Verify(descriptor, bytes.NewReader(body), root, "1.2.2", "agent", "amd64"); e != nil {
		t.Fatal(e)
	}
	for _, test := range []struct {
		name, current, component, arch string
		data, body                     []byte
		root                           ed25519.PublicKey
	}{
		{"rollback", "1.2.4", "agent", "amd64", descriptor, body, root},
		{"same", "1.2.3", "agent", "amd64", descriptor, body, root},
		{"unknown-current", "dev", "agent", "amd64", descriptor, body, root},
		{"component", "1.2.2", "updater", "amd64", descriptor, body, root},
		{"arch", "1.2.2", "agent", "386", descriptor, body, root},
		{"tamper", "1.2.2", "agent", "amd64", descriptor, []byte("different"), root},
		{"overrun", "1.2.2", "agent", "amd64", descriptor, append(bytes.Clone(body), 0), root},
		{"missing-root", "1.2.2", "agent", "amd64", descriptor, body, nil},
		{"extra", "1.2.2", "agent", "amd64", bytes.Replace(descriptor, []byte("{"), []byte(`{"url":"https://evil.invalid",`), 1), body, root},
		{"duplicate", "1.2.2", "agent", "amd64", bytes.Replace(descriptor, []byte("{"), []byte(`{"version":"1.2.3",`), 1), body, root},
		{"changed-signed-value", "1.2.2", "agent", "amd64", bytes.Replace(descriptor, []byte("1.2.3"), []byte("2.0.0"), 1), body, root},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, e := Verify(test.data, bytes.NewReader(test.body), test.root, test.current, test.component, test.arch); e == nil {
				t.Fatal("accepted invalid release")
			}
		})
	}
	for _, raw := range []string{strings.Repeat(" ", 4097) + string(descriptor), string(descriptor) + "{}", strings.Replace(string(descriptor), `"schema_version"`, `"Schema_Version"`, 1)} {
		if _, e := Decode([]byte(raw)); e == nil {
			t.Fatal("noncanonical descriptor")
		}
	}
}
