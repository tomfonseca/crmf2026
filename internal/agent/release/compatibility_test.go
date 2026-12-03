package release

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"testing"
)

func TestV2BindsBothCompatibilityLimitsAndSeparatesV1(t *testing.T) {
	raw, body, _ := fixture(t)
	m, e := Decode(raw)
	if e != nil {
		t.Fatal(e)
	}
	public, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	defer clear(key)
	m.Schema = 2
	m.MaxSpoolSchema = 3
	m.ManagedStateSchema = 1
	m.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, message(m)))
	raw, _ = json.Marshal(m)
	if _, e = Verify(raw, bytes.NewReader(body), public, "1.2.2", "agent", "amd64"); e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*Manifest){
		func(m *Manifest) { m.ManagedStateSchema = 2 }, func(m *Manifest) { m.MaxSpoolSchema = 4 },
		func(m *Manifest) { m.Schema = 1 }, func(m *Manifest) { m.ManagedStateSchema = 0 },
	} {
		bad := m
		change(&bad)
		b, _ := json.Marshal(bad)
		if _, e = Verify(b, bytes.NewReader(body), public, "1.2.2", "agent", "amd64"); e == nil {
			t.Fatal("compatibility tampering accepted")
		}
	}
}
