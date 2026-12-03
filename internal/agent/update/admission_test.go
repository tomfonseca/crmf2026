package update

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/agent/release"
)

func TestMetadataAndEdSignatureAloneNeverAuthorizeAnExecutable(t *testing.T) {
	root := filepath.Join(t.TempDir(), "signed-candidate")
	if privatefs.CreateSystem(root) != nil {
		t.Fatal("candidate root")
	}
	artifact := filepath.Join(root, "unsigned.fixture")
	body := []byte("not an executable; Authenticode must refuse")
	f, e := privatefs.NewSystemFile(artifact)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.Write(body); e != nil {
		t.Fatal(e)
	}
	if f.Close() != nil {
		t.Fatal("close")
	}
	sum := sha256.Sum256(body)
	pub, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	defer clear(key)
	m := release.Manifest{Schema: 2, Component: "agent", Version: "1.2.0", Architecture: "amd64", Size: int64(len(body)), SHA256: hex.EncodeToString(sum[:]), MinSpoolSchema: 3, MaxSpoolSchema: 3, ManagedStateSchema: 1}
	msg := fmt.Sprintf("CRMF/release-admission/v2\x00%d\n%s\n%s\n%s\n%d\n%s\n%d\n%d\n%d\n", m.Schema, m.Component, m.Version, m.Architecture, m.Size, m.SHA256, m.MinSpoolSchema, m.MaxSpoolSchema, m.ManagedStateSchema)
	m.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, []byte(msg)))
	descriptor := filepath.Join(root, "descriptor.json")
	f, e = privatefs.NewSystemFile(descriptor)
	if e != nil {
		t.Fatal(e)
	}
	if json.NewEncoder(f).Encode(m) != nil {
		t.Fatal("descriptor")
	}
	if f.Close() != nil {
		t.Fatal("close")
	}
	if _, e = Admit(context.Background(), artifact, descriptor, pub); e == nil {
		t.Fatal("unsigned native artifact admitted")
	}
}
