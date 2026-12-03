package parquetenvelope_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/parquetenvelope"
	"github.com/crmf/crmf/internal/testparquet"
)

func digest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func TestRejectsCorruptOrMismatchedEnvelopeWithoutPartialResult(t *testing.T) {
	cases := map[string]func([]byte) ([]byte, int64, string){
		"truncated":        func(b []byte) ([]byte, int64, string) { return b[:276], 277, testparquet.TwoRowsSHA256 },
		"trailing":         func(b []byte) ([]byte, int64, string) { return append(b, 9), 277, testparquet.TwoRowsSHA256 },
		"digest":           func(b []byte) ([]byte, int64, string) { return b, 277, strings.Repeat("0", 64) },
		"header":           func(b []byte) ([]byte, int64, string) { b[0] = 'X'; return b, 277, digest(b) },
		"trailer":          func(b []byte) ([]byte, int64, string) { b[len(b)-1] = 'X'; return b, 277, digest(b) },
		"encrypted header": func(b []byte) ([]byte, int64, string) { copy(b[:4], "PARE"); return b, 277, digest(b) },
		"encrypted footer": func(b []byte) ([]byte, int64, string) { copy(b[len(b)-4:], "PARE"); return b, 277, digest(b) },
		"empty footer": func(b []byte) ([]byte, int64, string) {
			binary.LittleEndian.PutUint32(b[len(b)-8:], 0)
			return b, 277, digest(b)
		},
		"overlapping footer": func(b []byte) ([]byte, int64, string) {
			binary.LittleEndian.PutUint32(b[len(b)-8:], 266)
			return b, 277, digest(b)
		},
		"huge footer": func(b []byte) ([]byte, int64, string) {
			binary.LittleEndian.PutUint32(b[len(b)-8:], math.MaxUint32)
			return b, 277, digest(b)
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			b, size, hash := change(testparquet.TwoRows())
			got, e := parquetenvelope.Inspect(context.Background(), bytes.NewReader(b), size, hash)
			if !errors.Is(e, parquetenvelope.ErrInvalid) || got != (parquetenvelope.Inspection{}) {
				t.Fatalf("invalid bytes partially/successfully inspected: %+v %v", got, e)
			}
		})
	}
}

type noRead struct{}

func (noRead) ReadAt([]byte, int64) (int, error) { panic("invalid descriptor must not read") }

func TestDescriptorBoundsBeforeReading(t *testing.T) {
	for _, size := range []int64{-1, 0, 12, parquetenvelope.MaxBytes + 1, math.MaxInt64} {
		if got, e := parquetenvelope.Inspect(context.Background(), noRead{}, size, testparquet.TwoRowsSHA256); !errors.Is(e, parquetenvelope.ErrInvalid) || got != (parquetenvelope.Inspection{}) {
			t.Fatal("size gate bypassed", got, e)
		}
	}
	for _, hash := range []string{"", strings.ToUpper(testparquet.TwoRowsSHA256), strings.Repeat("x", 64), testparquet.TwoRowsSHA256 + "0"} {
		if _, e := parquetenvelope.Inspect(context.Background(), noRead{}, 277, hash); !errors.Is(e, parquetenvelope.ErrInvalid) {
			t.Fatal("hash gate bypassed", e)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, e := parquetenvelope.Inspect(ctx, noRead{}, 277, testparquet.TwoRowsSHA256); !errors.Is(e, parquetenvelope.ErrUnavailable) || got != (parquetenvelope.Inspection{}) {
		t.Fatal("cancelled input read", got, e)
	}
}

type broken struct {
	cancel context.CancelFunc
	mode   string
	reads  int
}

func (b *broken) ReadAt(p []byte, _ int64) (int, error) {
	b.reads++
	if b.cancel != nil {
		b.cancel()
	}
	switch b.mode {
	case "no progress":
		return 0, nil
	case "invalid count":
		return len(p) + 1, nil
	case "negative count":
		return -1, nil
	case "cancel":
		return len(p), nil
	}
	return 0, errors.New("synthetic private reader details must not escape")
}

func TestReadFailureAndMidReadCancellationAreSanitized(t *testing.T) {
	for _, mode := range []string{"error", "no progress", "invalid count", "negative count", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			r := &broken{mode: mode}
			if mode == "cancel" {
				r.cancel = cancel
			}
			got, e := parquetenvelope.Inspect(ctx, r, 277, testparquet.TwoRowsSHA256)
			if e != parquetenvelope.ErrUnavailable || got != (parquetenvelope.Inspection{}) || r.reads != 1 {
				t.Fatal("read error leaked partial state/details or retried", got, e, r.reads)
			}
		})
	}
}

func framed(size, footer int) []byte {
	b := make([]byte, size)
	copy(b, "PAR1")
	copy(b[len(b)-4:], "PAR1")
	binary.LittleEndian.PutUint32(b[len(b)-8:], uint32(footer))
	return b
}

func TestFramingIsNotParquetValidityOrRowEvidence(t *testing.T) {
	// Deliberately NON-Thrift footer + no data pages. Frame/hash agree, nothing more.
	b := framed(15, 3)
	copy(b[4:7], "bad")
	got, e := parquetenvelope.Inspect(context.Background(), bytes.NewReader(b), 15, digest(b))
	if e != nil || got.FooterBytes != 3 {
		t.Fatal("envelope must not pretend to decode metadata", got, e)
	}
}

type counted struct {
	r         *bytes.Reader
	read, max int
	fullEOF   bool
}

func (c *counted) ReadAt(p []byte, o int64) (int, error) {
	if len(p) > c.max {
		c.max = len(p)
	}
	n, e := c.r.ReadAt(p, o)
	c.read += n
	if c.fullEOF && n == len(p) {
		return n, io.EOF
	}
	return n, e
}

func TestChunkBoundariesFooterCeilingAndFullReadEOF(t *testing.T) {
	for _, size := range []int{13, 32768, 32769, 32772, 32775, 32776, 65548} {
		footer := 1
		if size == 65548 {
			footer = 65536
		}
		b := framed(size, footer)
		c := &counted{r: bytes.NewReader(b), fullEOF: true}
		got, e := parquetenvelope.Inspect(context.Background(), c, int64(size), digest(b))
		if e != nil || got.FooterBytes != int64(footer) || c.max > 32768 || c.read != size {
			t.Fatalf("boundary%d: %+v max=%d read=%d err=%v", size, got, c.max, c.read, e)
		}
	}
	b := framed(65549, 65537)
	if _, e := parquetenvelope.Inspect(context.Background(), bytes.NewReader(b), int64(len(b)), digest(b)); !errors.Is(e, parquetenvelope.ErrInvalid) {
		t.Fatal("footer ceiling bypassed", e)
	}
}

func FuzzEnvelope(f *testing.F) {
	f.Add(testparquet.TwoRows())
	f.Add([]byte("not parquet"))
	f.Add(framed(13, 1))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 1<<20 {
			t.Skip("fuzz allocation budget")
		}
		got, e := parquetenvelope.Inspect(context.Background(), bytes.NewReader(b), int64(len(b)), digest(b))
		if e != nil && got != (parquetenvelope.Inspection{}) {
			t.Fatal("partial result on malformed input")
		}
		if e == nil && (got.Bytes != int64(len(b)) || got.FooterBytes < 1 || got.FooterBytes > parquetenvelope.MaxFooterBytes) {
			t.Fatal("bounds bypassed")
		}
	})
}
