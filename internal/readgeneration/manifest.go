// Package readgeneration inspects bounded, immutable sales_items descriptor sets. It does
// NOT prove source snapshot continuity, verify payload/Parquet bytes, authenticate
// a device, implement durable ordering/replay, or authorize coverage/deletion.
package readgeneration

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"math"
	"regexp"
	"time"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/google/uuid"
)

const (
	MaxParts = 256
	MaxRows  = batchmeta.MaxRows
	MaxBytes = batchmeta.MaxBytes
)

var ErrInvalid = errors.New("read generation descriptors invalid")
var connector = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
var zone = regexp.MustCompile(`^[A-Za-z0-9_+-]+(/[A-Za-z0-9_+-]+){1,3}$`)

// Binding must be resolved/revalidated by future authenticated callers, never
// adopted from selectors. DeviceID is not a substitute for live admission.
type Binding struct {
	TenantID uuid.UUID
	StoreID  uuid.UUID
	DeviceID uuid.UUID
}

// Part identifies a local immutable part, NOT a server-assigned raw batch ID.
// Index is one-based; a future durable registry must bind part IDs to raw receipts.
type Part struct {
	Index  uint32
	ID     uuid.UUID
	Rows   int64
	Bytes  int64
	SHA256 [32]byte
}

// Manifest is an INTERNAL typed candidate, not a JSON/wire contract. From/To are
// inclusive local dates. Timezone is grammar-checked only, not loaded/approved.
// Sequence allocation/durability and source coherence are NOT checked here.
type Manifest struct {
	Version   uint32
	Binding   Binding
	ID        uuid.UUID
	Sequence  uint64
	From      string
	To        string
	Timezone  string
	Connector string
	Stream    string
	Track     string
	Rows      int64
	Bytes     int64
	Parts     []Part
}

// ObservedPart must come from future independently verified raw/decoded payloads
// and registry binding. Struct construction itself does NOT verify any bytes.
type ObservedPart struct {
	Binding      Binding
	GenerationID uuid.UUID
	Part         Part
}

// Inspection reports descriptor agreement only. Zero rows are NOT known business
// zero/complete coverage. Digest is a commitment, NOT a signature or apply permit.
type Inspection struct {
	Rows   int64
	Bytes  int64
	Parts  int
	Digest [32]byte
}

// InspectDescriptors has no I/O, clocks, key generation, retries or retained
// slices. Observations may arrive in any order; manifest parts must be ordinal.
// Errors are sanitized and return a zero result, never a partial inspection.
func InspectDescriptors(m Manifest, observed []ObservedPart) (Inspection, error) {
	zero := Inspection{}
	if len(m.From) != 10 || len(m.To) != 10 || len(m.Connector) < 1 || len(m.Connector) > 64 || m.Version != 1 || m.Stream != "sales_items" || m.Binding.TenantID == uuid.Nil || m.Binding.StoreID == uuid.Nil || m.Binding.DeviceID == uuid.Nil || m.ID == uuid.Nil || m.Sequence == 0 || m.Sequence > math.MaxInt64 || !connector.MatchString(m.Connector) || len(m.Timezone) > 128 || (m.Timezone != "UTC" && !zone.MatchString(m.Timezone)) || (m.Track != "hot" && m.Track != "cold") {
		return zero, ErrInvalid
	}
	from, e1 := time.Parse("2006-01-02", m.From)
	to, e2 := time.Parse("2006-01-02", m.To)
	if e1 != nil || e2 != nil || len(m.From) != 10 || len(m.To) != 10 || from.Year() < 2000 || to.Year() > 2100 || to.Before(from) || to.Sub(from) > 30*24*time.Hour || len(m.Parts) < 1 || len(m.Parts) > MaxParts || len(observed) != len(m.Parts) || m.Rows < 0 || m.Rows > MaxRows || m.Bytes < 1 || m.Bytes > MaxBytes {
		return zero, ErrInvalid
	}
	expected := make(map[uuid.UUID]Part, len(m.Parts))
	var rows, size int64
	for i, part := range m.Parts {
		if part.Index != uint32(i+1) || part.ID == uuid.Nil || part.Rows < 0 || part.Rows > MaxRows || part.Bytes < 1 || part.Bytes > MaxBytes || rows > MaxRows-part.Rows || size > MaxBytes-part.Bytes {
			return zero, ErrInvalid
		}
		if _, duplicate := expected[part.ID]; duplicate {
			return zero, ErrInvalid
		}
		expected[part.ID] = part
		rows += part.Rows
		size += part.Bytes
	}
	if rows != m.Rows || size != m.Bytes {
		return zero, ErrInvalid
	}
	for _, part := range observed {
		want, exists := expected[part.Part.ID]
		if !exists || part.Binding != m.Binding || part.GenerationID != m.ID || part.Part != want {
			return zero, ErrInvalid
		}
		delete(expected, part.Part.ID)
	}
	if len(expected) != 0 {
		return zero, ErrInvalid
	}
	// Canonical domain-separated binary commitment. All strings are ASCII and
	// length-bounded by validation; no ambiguous concatenation/JSON field order.
	h := sha256.New()
	_, _ = h.Write([]byte("CRMF/read-generation-descriptors/v1\x00"))
	put64 := func(n uint64) {
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], n)
		_, _ = h.Write(b[:])
	}
	putString := func(s string) {
		var b [2]byte
		binary.BigEndian.PutUint16(b[:], uint16(len(s)))
		_, _ = h.Write(b[:])
		_, _ = h.Write([]byte(s))
	}
	for _, id := range []uuid.UUID{m.Binding.TenantID, m.Binding.StoreID, m.Binding.DeviceID, m.ID} {
		_, _ = h.Write(id[:])
	}
	put64(m.Sequence)
	for _, s := range []string{m.From, m.To, m.Timezone, m.Connector, m.Stream, m.Track} {
		putString(s)
	}
	put64(uint64(m.Rows))
	put64(uint64(m.Bytes))
	put64(uint64(len(m.Parts)))
	for _, part := range m.Parts {
		put64(uint64(part.Index))
		_, _ = h.Write(part.ID[:])
		put64(uint64(part.Rows))
		put64(uint64(part.Bytes))
		_, _ = h.Write(part.SHA256[:])
	}
	out := Inspection{Rows: rows, Bytes: size, Parts: len(m.Parts)}
	copy(out.Digest[:], h.Sum(nil))
	return out, nil
}
