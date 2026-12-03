// Package deviceproof defines the byte-exact v1 messages shared by agent and
// server. It imports no server configuration, session or database packages.
package deviceproof

import (
	"crypto/ed25519"
	"github.com/google/uuid"
)

// PairMessage binds a canonical QG code to the enrolling Ed25519 public key.
// Callers validate code/key lengths before signing or verifying.
func PairMessage(code string, public ed25519.PublicKey) []byte {
	b := append([]byte("CRMF/device-pair/v1\x00"), []byte(code)...)
	b = append(b, 0)
	return append(b, public...)
}

// PairStateMessage authorizes only current-binding confirmation, never pairing
// or access-token issuance. Public key and UUID are raw canonical bytes.
func PairStateMessage(public ed25519.PublicKey, challenge uuid.UUID, nonce []byte) []byte {
	b := append([]byte("CRMF/device-pair-state/v1\x00"), public...)
	b = append(b, challenge[:]...)
	return append(b, nonce...)
}

// ChallengeMessage binds a 32-byte server nonce to both opaque identities.
// UUIDs are their canonical 16-byte representation, not encoded JSON strings.
func ChallengeMessage(device, challenge uuid.UUID, nonce []byte) []byte {
	b := append([]byte("CRMF/device-session/v1\x00"), device[:]...)
	b = append(b, challenge[:]...)
	return append(b, nonce...)
}
