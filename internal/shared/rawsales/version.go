package rawsales

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
)

// VersionHash hashes the twelve raw cells in Cells order. Each NULL is a single
// zero byte; text is a one byte followed by its uint64 big-endian byte length
// and exact UTF-8 bytes (no normalization). Thus NULL, empty text, cell order
// and boundaries are unambiguous. This encoding is stable across platforms.
func VersionHash(r Row) string {
	h := sha256.New()
	for _, cell := range r.Cells() {
		if cell == nil {
			_, _ = h.Write([]byte{0})
			continue
		}
		var prefix [9]byte
		prefix[0] = 1
		binary.BigEndian.PutUint64(prefix[1:], uint64(len(*cell)))
		_, _ = h.Write(prefix[:])
		_, _ = h.Write([]byte(*cell))
	}
	return hex.EncodeToString(h.Sum(nil))
}
