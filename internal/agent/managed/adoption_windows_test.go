//go:build windows

package managed

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

func TestNativeAdoptionPreservesOriginalIdentityWithoutPairing(t *testing.T) {
	ctx := context.Background()
	p, e := ReadProfile(strings.NewReader(profileJSON))
	if e != nil {
		t.Fatal(e)
	}
	identity := rawprotocol.Identity{DeviceID: uuid.New(), TenantID: p.ExpectedTenantID, StoreID: p.ExpectedStoreID}
	p.ExpectedDeviceID = &identity.DeviceID
	public, original, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	defer clear(original)
	installation := uuid.New()
	root := filepath.Join(t.TempDir(), "new-adopted-agent")
	password := []byte("synthetic-native-adoption-password")
	defer clear(password)
	target, e := AdoptOriginal(ctx, root, p, password, installation, identity, original)
	if e != nil {
		t.Fatal(e)
	}
	state, e := target.VerifyOriginal(ctx, p, installation, identity, public)
	if e != nil || state.Phase != "paired" || state.InstallationID != installation || state.Identity != identity {
		t.Fatal("original binding not adopted", e)
	}
	key, recovered, e := target.secrets()
	if e != nil || !bytes.Equal(key, original) || !bytes.Equal(recovered, password) {
		t.Fatal("original key/password not resealed")
	}
	clear(key)
	clear(recovered)
	ciphertext, e := os.ReadFile(filepath.Join(root, "secrets.bin"))
	if e != nil || bytes.Contains(ciphertext, password) || bytes.Contains(ciphertext, original) || bytes.Contains(ciphertext, original[:32]) {
		t.Fatal("plaintext credential/seed on disk")
	}
	if _, e = target.Pair(ctx, "ABCD2345", nil); e == nil {
		t.Fatal("adopted target attempted a second enrollment")
	}
	if target.Close() != nil {
		t.Fatal("close")
	}
	reopened, e := Open(ctx, root)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	if _, e = reopened.VerifyOriginal(ctx, p, installation, identity, public); e != nil {
		t.Fatal("original binding did not survive reopen", e)
	}
	wrong := p
	wrong.IntervalSeconds++
	if _, e = reopened.VerifyOriginal(ctx, wrong, installation, identity, public); e == nil {
		t.Fatal("another plan accepted")
	}
	otherPublic, otherKey, _ := ed25519.GenerateKey(rand.Reader)
	defer clear(otherKey)
	if _, e = reopened.VerifyOriginal(ctx, p, installation, identity, otherPublic); e == nil {
		t.Fatal("different key accepted")
	}
	if _, e = AdoptOriginal(ctx, root, p, password, installation, identity, original); e == nil {
		t.Fatal("existing directory adopted/replaced")
	}
	after, _ := os.ReadFile(filepath.Join(root, "secrets.bin"))
	if !bytes.Equal(after, ciphertext) {
		t.Fatal("original ciphertext rewritten")
	}
}
func TestNativeAdoptionRejectsForeignBindingAndMalformedKeyBeforeCreation(t *testing.T) {
	p, e := ReadProfile(strings.NewReader(profileJSON))
	if e != nil {
		t.Fatal(e)
	}
	identity := rawprotocol.Identity{DeviceID: uuid.New(), TenantID: p.ExpectedTenantID, StoreID: p.ExpectedStoreID}
	p.ExpectedDeviceID = &identity.DeviceID
	_, original, _ := ed25519.GenerateKey(rand.Reader)
	defer clear(original)
	for _, kind := range []string{"device", "tenant", "key", "installation"} {
		q := p
		id := identity
		key := bytes.Clone(original)
		iid := uuid.New()
		switch kind {
		case "device":
			id.DeviceID = uuid.New()
		case "tenant":
			id.TenantID = uuid.New()
		case "key":
			key[63] ^= 1
		case "installation":
			iid = uuid.Nil
		}
		root := filepath.Join(t.TempDir(), "must-remain-absent")
		s, e := AdoptOriginal(context.Background(), root, q, []byte("synthetic-password"), iid, id, key)
		clear(key)
		if e == nil || s != nil {
			t.Fatal("invalid adoption accepted", kind)
		}
		if _, e = os.Lstat(root); !os.IsNotExist(e) {
			t.Fatal("invalid adoption touched target", kind)
		}
	}
}
