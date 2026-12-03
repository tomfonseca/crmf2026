// Package parquetenvelope checks exact opaque bytes and PAR1 framing BEFORE any
// metadata/page decoder. It is NOT a Parquet parser: it does not inspect Thrift,
// columns, rows, codecs, values, source coherence, identity, policy or coverage.
package parquetenvelope

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"strings"

	"github.com/crmf/crmf/internal/batchmeta"
)

const MaxBytes = batchmeta.MaxBytes

// MaxFooterBytes is a defensive pre-decoder ceiling, NOT an allocator budget for
// Thrift/Arrow or a guarantee that the footer/pages are safe to parse.
const MaxFooterBytes int64 = 64 << 10

var ErrInvalid = errors.New("parquet envelope or digest invalid")
var ErrUnavailable = errors.New("parquet envelope read unavailable")

// Inspection deliberately contains NO Rows, ValidParquet or CanApply flag.
// FooterBytes is the bounded DECLARED footer span, not decoded metadata.
type Inspection struct {
	Bytes       int64
	SHA256      string
	FooterBytes int64
}

// Inspect reads from an already-open IMMUTABLE source supplied by the caller.
// It opens/retains/closes nothing and never obtains selectors or a path from data.
// Source must expose the WHOLE stored object, not a size-truncated reader view.
// Reads at most size+1 bytes in32KiB chunks, constant own-buffer memory. It checks
// context between reads, but cannot preempt a blocked/arbitrary ReaderAt.
// Callers own source lifetime, stability, deadlines and concurrency budgets.
// No ObservedPart is manufactured: actual decoded row count is still unknown.
func Inspect(ctx context.Context, src io.ReaderAt, size int64, expectedSHA256 string) (Inspection, error) {
	zero := Inspection{}
	if ctx.Err() != nil || src == nil {
		return zero, ErrUnavailable
	}
	if size < 13 || size > MaxBytes || len(expectedSHA256) != 64 || strings.ToLower(expectedSHA256) != expectedSHA256 {
		return zero, ErrInvalid
	}
	if _, e := hex.DecodeString(expectedSHA256); e != nil {
		return zero, ErrInvalid
	}
	h := sha256.New()
	var buffer [32 << 10]byte
	var header [4]byte
	var tail [8]byte
	var offset int64
	for offset < size {
		if ctx.Err() != nil {
			return zero, ErrUnavailable
		}
		want := int64(len(buffer))
		if size-offset < want {
			want = size - offset
		}
		n, e := src.ReadAt(buffer[:want], offset)
		if ctx.Err() != nil {
			return zero, ErrUnavailable
		}
		if n < 0 || int64(n) > want {
			return zero, ErrUnavailable
		}
		if int64(n) != want || e != nil && !errors.Is(e, io.EOF) {
			if errors.Is(e, io.EOF) || errors.Is(e, io.ErrUnexpectedEOF) {
				return zero, ErrInvalid
			}
			return zero, ErrUnavailable
		}
		if offset == 0 {
			copy(header[:], buffer[:4])
		}
		if n >= len(tail) {
			copy(tail[:], buffer[n-len(tail):n])
		} else {
			copy(tail[:], tail[n:])
			copy(tail[len(tail)-n:], buffer[:n])
		}
		_, _ = h.Write(buffer[:n]) // hash.Hash.Write always succeeds.
		offset += int64(n)
	}
	var extra [1]byte
	n, e := src.ReadAt(extra[:], size)
	if ctx.Err() != nil {
		return zero, ErrUnavailable
	}
	if n > 0 {
		return zero, ErrInvalid
	}
	if n != 0 || !errors.Is(e, io.EOF) {
		return zero, ErrUnavailable
	}
	actual := hex.EncodeToString(h.Sum(nil))
	if actual != expectedSHA256 || !bytes.Equal(header[:], []byte("PAR1")) || !bytes.Equal(tail[4:], []byte("PAR1")) {
		return zero, ErrInvalid
	}
	footer := int64(binary.LittleEndian.Uint32(tail[:4]))
	if footer < 1 || footer > MaxFooterBytes || footer > size-12 {
		return zero, ErrInvalid
	}
	return Inspection{Bytes: size, SHA256: actual, FooterBytes: footer}, nil
}
