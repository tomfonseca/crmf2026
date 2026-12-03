// Package custody seals bounded secrets with native machine-scope Windows DPAPI.
// It does NOT create/adopt installation identities, persist files or replace ACLs.
package custody

import (
	"crypto/sha256"
	"errors"

	"github.com/google/uuid"
)

const MaxPlaintext = 4096
const MaxCiphertext = 16384

var ErrUnavailable = errors.New("machine DPAPI custody unavailable; preserve original installation identity and ciphertext; no fallback or key replacement")

func entropy(installation uuid.UUID) [32]byte {
	return sha256.Sum256(append([]byte("CRMF/agent-machine-secrets/v1\x00"), installation[:]...))
}
func Seal(installation uuid.UUID, plaintext []byte) ([]byte, error) {
	if installation == uuid.Nil || len(plaintext) < 1 || len(plaintext) > MaxPlaintext {
		return nil, ErrUnavailable
	}
	return nativeSeal(installation, plaintext)
}
func Open(installation uuid.UUID, ciphertext []byte) ([]byte, error) {
	if installation == uuid.Nil || len(ciphertext) < 1 || len(ciphertext) > MaxCiphertext {
		return nil, ErrUnavailable
	}
	return nativeOpen(installation, ciphertext)
}
