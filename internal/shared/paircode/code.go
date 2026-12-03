// Package paircode defines the closed, case-sensitive invitation alphabet.
package paircode

import (
	"crypto/rand"
	"strings"
)

const Alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func Valid(code string) bool {
	if len(code) != 8 {
		return false
	}
	for i := 0; i < len(code); i++ {
		if !strings.ContainsRune(Alphabet, rune(code[i])) {
			return false
		}
	}
	return true
}

// New returns eight uniform base32 symbols (40 bits); 32 divides 256.
func New() (string, error) {
	var b [8]byte
	if _, e := rand.Read(b[:]); e != nil {
		return "", e
	}
	for i := range b {
		b[i] = Alphabet[b[i]&31]
	}
	return string(b[:]), nil
}
