package deviceauth_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"testing"

	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/google/uuid"
)

func TestExplicitSigningMaterialAndDomainSeparatedMessages(t *testing.T) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = deviceauth.NewSigner(key, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if _, err = deviceauth.NewSigner(key, uuid.Nil); err == nil {
		t.Fatal("missing key version accepted")
	}
	corrupt := bytes.Clone(key)
	corrupt[len(corrupt)-1] ^= 1
	if _, err = deviceauth.NewSigner(corrupt, uuid.New()); err == nil {
		t.Fatal("inconsistent seed/public material accepted")
	}
	a, b := uuid.New(), uuid.New()
	nonce := bytes.Repeat([]byte{1}, 32)
	x := deviceproof.ChallengeMessage(a, b, nonce)
	y := deviceproof.PairMessage("ABCDEFGH", key.Public().(ed25519.PublicKey))
	if bytes.Equal(x, y) || bytes.Equal(x, deviceproof.ChallengeMessage(b, a, nonce)) {
		t.Fatal("proofs not purpose/device/challenge bound")
	}
}
