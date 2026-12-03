package deviceproof_test

import (
	"bytes"
	"crypto/ed25519"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/google/uuid"
)

func TestPairStateMessageHasIndependentExactDomain(t *testing.T) {
	public := ed25519.PublicKey(bytes.Repeat([]byte{0x11}, 32))
	challenge := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	nonce := bytes.Repeat([]byte{0x33}, 32)
	expected := []byte("CRMF/device-pair-state/v1\x00" + strings.Repeat("\x11", 32) + strings.Repeat("\x22", 16) + strings.Repeat("\x33", 32))
	got := deviceproof.PairStateMessage(public, challenge, nonce)
	if !bytes.Equal(got, expected) {
		t.Fatal("pair state encoding disagrees with v1 bytes")
	}
	if bytes.Equal(got, deviceproof.ChallengeMessage(challenge, challenge, nonce)) || bytes.Equal(got, deviceproof.PairMessage("ABCDEFGH", public)) {
		t.Fatal("proof domains alias")
	}
}
