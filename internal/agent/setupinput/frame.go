// Package setupinput implements the single-use local setup secret frame.
// It does not authenticate callers, grant privileges, open state or retry writes.
package setupinput

import (
	"encoding/binary"
	"errors"
	"io"
	"unicode/utf8"
)

const Password byte = 1
const PairCode byte = 2
const Maximum = 1024

var ErrInput = errors.New("setup input unavailable; preserve original state")

// Read consumes exactly one frame and EOF. On success the caller owns and must
// clear the returned bytes. No line/text fallback or secret-bearing errors.
func Read(r io.Reader, purpose byte) ([]byte, error) {
	if r == nil || (purpose != Password && purpose != PairCode) {
		return nil, ErrInput
	}
	var header [11]byte
	defer clear(header[:])
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, ErrInput
	}
	if string(header[:8]) != "CRMFSEC1" || header[8] != purpose {
		return nil, ErrInput
	}
	n := int(binary.BigEndian.Uint16(header[9:]))
	if n < 1 || n > Maximum || purpose == PairCode && n != 8 {
		return nil, ErrInput
	}
	secret := make([]byte, n)
	reject := func() ([]byte, error) { clear(secret); return nil, ErrInput }
	if _, err := io.ReadFull(r, secret); err != nil {
		return reject()
	}
	var extra [1]byte
	defer clear(extra[:])
	count, err := r.Read(extra[:])
	if count != 0 || err != io.EOF || !utf8.Valid(secret) {
		return reject()
	}
	for _, c := range secret {
		if c == 0 || c == '\r' || c == '\n' {
			return reject()
		}
	}
	return secret, nil
}
