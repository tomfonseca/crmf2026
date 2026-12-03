package deviceproof_test

import (
	"bytes"
	"crypto/ed25519"
	"testing"

	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/google/uuid"
)

func TestV1WireBytesAreStableAndOwned(t *testing.T) {
	public := ed25519.PublicKey(bytes.Repeat([]byte{0x44}, 32))
	pair := deviceproof.PairMessage("ABCDEFGH", public)
	want := append([]byte("CRMF/device-pair/v1\x00ABCDEFGH\x00"), public...)
	if !bytes.Equal(pair, want) {
		t.Fatal("pair proof wire format changed")
	}
	public[0] ^= 1
	if !bytes.Equal(pair, want) {
		t.Fatal("message aliases caller key")
	}
	device := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	challenge := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	nonce := bytes.Repeat([]byte{0x33}, 32)
	got := deviceproof.ChallengeMessage(device, challenge, nonce)
	want = append([]byte("CRMF/device-session/v1\x00"), device[:]...)
	want = append(want, challenge[:]...)
	want = append(want, nonce...)
	if !bytes.Equal(got, want) {
		t.Fatal("challenge proof wire format changed")
	}
	nonce[0] ^= 1
	if !bytes.Equal(got, want) {
		t.Fatal("message aliases caller nonce")
	}
}
