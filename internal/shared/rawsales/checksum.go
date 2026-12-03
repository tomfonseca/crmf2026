package rawsales

import (
	"hash/crc32"
	"strings"
)

// Checksum is the order-independent count, sum and xor of canonical row CRCs.
// This is a change detector, not a cryptographic integrity proof.
type Checksum struct {
	Count int64
	Sum   uint64
	Xor   uint32
}

// RowCRC matches MariaDB CRC32(CONCAT_WS(CHAR(31), IFNULL(CAST(... AS CHAR),
// '\\N'), ...)) in Cells order. Text is preserved, including decimal scale.
// Per the source contract, NULL and a literal backslash-N share a CRC.
func RowCRC(r Row) uint32 {
	var b strings.Builder
	for i, cell := range r.Cells() {
		if i > 0 {
			b.WriteByte(31)
		}
		if cell == nil {
			b.WriteString(`\N`)
		} else {
			b.WriteString(*cell)
		}
	}
	return crc32.ChecksumIEEE([]byte(b.String()))
}

// Sum aggregates raw rows without depending on their order.
func Sum(rows []Row) Checksum {
	var sum Checksum
	for _, r := range rows {
		crc := RowCRC(r)
		sum.Count++
		sum.Sum += uint64(crc)
		sum.Xor ^= crc
	}
	return sum
}
