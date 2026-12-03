package readgeneration_test

import (
	"encoding/hex"
	"errors"
	"math"
	"testing"

	"github.com/crmf/crmf/internal/readgeneration"
	"github.com/google/uuid"
)

func fixture() (readgeneration.Manifest, []readgeneration.ObservedPart) {
	binding := readgeneration.Binding{
		TenantID: uuid.MustParse("11111111-1111-4111-8111-111111111111"),
		StoreID:  uuid.MustParse("22222222-2222-4222-8222-222222222222"),
		DeviceID: uuid.MustParse("33333333-3333-4333-8333-333333333333"),
	}
	part := readgeneration.Part{Index: 1, ID: uuid.MustParse("55555555-5555-4555-8555-555555555555"), Rows: 2, Bytes: 3, SHA256: [32]byte{1}}
	m := readgeneration.Manifest{
		Version: 1, Binding: binding,
		ID: uuid.MustParse("44444444-4444-4444-8444-444444444444"), Sequence: 1,
		From: "2026-04-01", To: "2026-04-01", Timezone: "America/Sao_Paulo",
		Connector: "candidate-v1", Stream: "sales_items", Track: "cold", Rows: 2, Bytes: 3, Parts: []readgeneration.Part{part},
	}
	return m, []readgeneration.ObservedPart{{Binding: binding, GenerationID: m.ID, Part: part}}
}

func TestInspectDescriptors(t *testing.T) {
	m, observed := fixture()
	got, err := readgeneration.InspectDescriptors(m, observed)
	if err != nil || got.Rows != 2 || got.Bytes != 3 || got.Parts != 1 {
		t.Fatalf("descriptor inspection = %+v, %v", got, err)
	}
	// Independently generated with Python hashlib/uuid/struct, not this function.
	const golden = "0d23aab3791cafb7c46d0128ac2b0a9d1f52f61268d8b3962f660edf6dd25dd3"
	if hex.EncodeToString(got.Digest[:]) != golden {
		t.Fatalf("canonical digest = %x", got.Digest)
	}
}

func TestRejectsMissingDuplicateAndForeignParts(t *testing.T) {
	cases := map[string]func(*readgeneration.Manifest, *[]readgeneration.ObservedPart){
		"no parts": func(m *readgeneration.Manifest, o *[]readgeneration.ObservedPart) {
			m.Parts = nil
			*o = nil
			m.Rows = 0
			m.Bytes = 0
		},
		"missing observed":  func(_ *readgeneration.Manifest, o *[]readgeneration.ObservedPart) { *o = nil },
		"extra observed":    func(_ *readgeneration.Manifest, o *[]readgeneration.ObservedPart) { *o = append(*o, (*o)[0]) },
		"ordinal gap":       func(m *readgeneration.Manifest, _ *[]readgeneration.ObservedPart) { m.Parts[0].Index = 2 },
		"part nil":          func(m *readgeneration.Manifest, _ *[]readgeneration.ObservedPart) { m.Parts[0].ID = uuid.Nil },
		"wrong part":        func(_ *readgeneration.Manifest, o *[]readgeneration.ObservedPart) { (*o)[0].Part.ID[0]++ },
		"other generation":  func(_ *readgeneration.Manifest, o *[]readgeneration.ObservedPart) { (*o)[0].GenerationID[0]++ },
		"other tenant":      func(_ *readgeneration.Manifest, o *[]readgeneration.ObservedPart) { (*o)[0].Binding.TenantID[0]++ },
		"other store":       func(_ *readgeneration.Manifest, o *[]readgeneration.ObservedPart) { (*o)[0].Binding.StoreID[0]++ },
		"other device":      func(_ *readgeneration.Manifest, o *[]readgeneration.ObservedPart) { (*o)[0].Binding.DeviceID[0]++ },
		"different hash":    func(_ *readgeneration.Manifest, o *[]readgeneration.ObservedPart) { (*o)[0].Part.SHA256[0]++ },
		"different rows":    func(_ *readgeneration.Manifest, o *[]readgeneration.ObservedPart) { (*o)[0].Part.Rows++ },
		"different bytes":   func(_ *readgeneration.Manifest, o *[]readgeneration.ObservedPart) { (*o)[0].Part.Bytes++ },
		"wrong total rows":  func(m *readgeneration.Manifest, _ *[]readgeneration.ObservedPart) { m.Rows++ },
		"wrong total bytes": func(m *readgeneration.Manifest, _ *[]readgeneration.ObservedPart) { m.Bytes++ },
		"negative rows":     func(m *readgeneration.Manifest, _ *[]readgeneration.ObservedPart) { m.Parts[0].Rows = -1 },
		"zero bytes":        func(m *readgeneration.Manifest, _ *[]readgeneration.ObservedPart) { m.Parts[0].Bytes = 0 },
		"part huge rows":    func(m *readgeneration.Manifest, _ *[]readgeneration.ObservedPart) { m.Parts[0].Rows = math.MaxInt64 },
		"part huge bytes":   func(m *readgeneration.Manifest, _ *[]readgeneration.ObservedPart) { m.Parts[0].Bytes = math.MaxInt64 },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			m, o := fixture()
			mutate(&m, &o)
			got, err := readgeneration.InspectDescriptors(m, o)
			if !errors.Is(err, readgeneration.ErrInvalid) || got != (readgeneration.Inspection{}) {
				t.Fatalf("bad descriptors returned partial/success: %+v, %v", got, err)
			}
		})
	}
}

func twoParts() (readgeneration.Manifest, []readgeneration.ObservedPart) {
	m, o := fixture()
	second := m.Parts[0]
	second.Index = 2
	second.ID[0]++
	m.Parts = append(m.Parts, second)
	m.Rows = 4
	m.Bytes = 6
	o = append(o, readgeneration.ObservedPart{Binding: m.Binding, GenerationID: m.ID, Part: second})
	return m, o
}

func TestArrivalOrderDoesNotChangeCommitment(t *testing.T) {
	m, o := twoParts()
	first, err := readgeneration.InspectDescriptors(m, o)
	if err != nil {
		t.Fatal(err)
	}
	o[0], o[1] = o[1], o[0]
	second, err := readgeneration.InspectDescriptors(m, o)
	if err != nil || first != second || second.Rows != 4 || second.Bytes != 6 {
		t.Fatal("arrival order changed descriptor commitment")
	}
	// Identical duplicate receipts do not fill a missing part.
	o[1] = o[0]
	if got, err := readgeneration.InspectDescriptors(m, o); err == nil || got != (readgeneration.Inspection{}) {
		t.Fatal("duplicate filled missing part")
	}
	m, o = twoParts()
	m.Parts[1].ID = m.Parts[0].ID
	if _, err := readgeneration.InspectDescriptors(m, o); err == nil {
		t.Fatal("duplicate manifest part accepted")
	}
	m, o = twoParts()
	m.Parts[0], m.Parts[1] = m.Parts[1], m.Parts[0]
	if _, err := readgeneration.InspectDescriptors(m, o); err == nil {
		t.Fatal("unordered manifest accepted")
	}
}

func TestEnvelopeBounds(t *testing.T) {
	cases := map[string]func(*readgeneration.Manifest){
		"version":           func(m *readgeneration.Manifest) { m.Version = 2 },
		"tenant":            func(m *readgeneration.Manifest) { m.Binding.TenantID = uuid.Nil },
		"store":             func(m *readgeneration.Manifest) { m.Binding.StoreID = uuid.Nil },
		"device":            func(m *readgeneration.Manifest) { m.Binding.DeviceID = uuid.Nil },
		"generation":        func(m *readgeneration.Manifest) { m.ID = uuid.Nil },
		"sequence zero":     func(m *readgeneration.Manifest) { m.Sequence = 0 },
		"sequence overflow": func(m *readgeneration.Manifest) { m.Sequence = math.MaxUint64 },
		"stream":            func(m *readgeneration.Manifest) { m.Stream = "products" },
		"track":             func(m *readgeneration.Manifest) { m.Track = "replace" },
		"connector":         func(m *readgeneration.Manifest) { m.Connector = "../unapproved" },
		"zone":              func(m *readgeneration.Manifest) { m.Timezone = "../UTC" },
		"zone empty":        func(m *readgeneration.Manifest) { m.Timezone = "" },
		"date invalid":      func(m *readgeneration.Manifest) { m.From = "2026-02-30" },
		"date zero":         func(m *readgeneration.Manifest) { m.From = "0000-00-00" },
		"date reversed":     func(m *readgeneration.Manifest) { m.To = "2026-03-31" },
		"too old":           func(m *readgeneration.Manifest) { m.From = "1999-12-31" },
		"too future":        func(m *readgeneration.Manifest) { m.To = "2101-01-01" },
		"too long":          func(m *readgeneration.Manifest) { m.To = "2026-05-02" },
		"totals overflow":   func(m *readgeneration.Manifest) { m.Bytes = math.MaxInt64 },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			m, o := fixture()
			mutate(&m)
			if got, err := readgeneration.InspectDescriptors(m, o); !errors.Is(err, readgeneration.ErrInvalid) || got != (readgeneration.Inspection{}) {
				t.Fatal("invalid envelope accepted")
			}
		})
	}
}

func TestEmptyPayloadRowsStillNeedsAConservedPart(t *testing.T) {
	m, o := fixture()
	m.Rows = 0
	m.Parts[0].Rows = 0
	o[0].Part.Rows = 0
	got, err := readgeneration.InspectDescriptors(m, o)
	if err != nil || got.Rows != 0 || got.Parts != 1 || got.Bytes != 3 {
		t.Fatal("zero-row nonempty part not inspectable")
	}
	// Inspection is NOT a zero-sale/complete-window claim or apply capability.
	m.Parts = nil
	o = nil
	if _, err := readgeneration.InspectDescriptors(m, o); err == nil {
		t.Fatal("absence of payload accepted as a generation")
	}
}

func TestAggregateCapsAndMaximumPartCount(t *testing.T) {
	m, _ := fixture()
	m.Parts = nil
	o := []readgeneration.ObservedPart{}
	for i := 1; i <= readgeneration.MaxParts; i++ {
		p := readgeneration.Part{Index: uint32(i), ID: uuid.UUID{0: 7, 14: byte(i >> 8), 15: byte(i)}, Rows: 1, Bytes: 1}
		m.Parts = append(m.Parts, p)
		o = append(o, readgeneration.ObservedPart{Binding: m.Binding, GenerationID: m.ID, Part: p})
	}
	m.Rows = 256
	m.Bytes = 256
	if _, err := readgeneration.InspectDescriptors(m, o); err != nil {
		t.Fatal(err)
	}
	m.Parts = append(m.Parts, m.Parts[0])
	o = append(o, o[0])
	if _, err := readgeneration.InspectDescriptors(m, o); err == nil {
		t.Fatal("part ceiling not enforced")
	}
	m, o = twoParts()
	m.Parts[0].Rows = readgeneration.MaxRows
	m.Parts[1].Rows = 1
	if _, err := readgeneration.InspectDescriptors(m, o); err == nil {
		t.Fatal("generation row cap not enforced")
	}
	m, o = twoParts()
	m.Parts[0].Bytes = readgeneration.MaxBytes
	m.Parts[1].Bytes = 1
	if _, err := readgeneration.InspectDescriptors(m, o); err == nil {
		t.Fatal("generation byte cap not enforced")
	}
}

func TestCommitmentBindsEnvelopeAndParts(t *testing.T) {
	base, o := fixture()
	original, err := readgeneration.InspectDescriptors(base, o)
	if err != nil {
		t.Fatal(err)
	}
	mutations := map[string]func(*readgeneration.Manifest){
		"tenant":      func(m *readgeneration.Manifest) { m.Binding.TenantID[0]++ },
		"store":       func(m *readgeneration.Manifest) { m.Binding.StoreID[0]++ },
		"device":      func(m *readgeneration.Manifest) { m.Binding.DeviceID[0]++ },
		"generation":  func(m *readgeneration.Manifest) { m.ID[0]++ },
		"sequence":    func(m *readgeneration.Manifest) { m.Sequence++ },
		"from":        func(m *readgeneration.Manifest) { m.From = "2026-03-31" },
		"to":          func(m *readgeneration.Manifest) { m.To = "2026-04-02" },
		"zone":        func(m *readgeneration.Manifest) { m.Timezone = "UTC" },
		"connector":   func(m *readgeneration.Manifest) { m.Connector = "candidate-v2" },
		"track":       func(m *readgeneration.Manifest) { m.Track = "hot" },
		"part id":     func(m *readgeneration.Manifest) { m.Parts[0].ID[0]++ },
		"part digest": func(m *readgeneration.Manifest) { m.Parts[0].SHA256[0]++ },
		"rows":        func(m *readgeneration.Manifest) { m.Rows++; m.Parts[0].Rows++ },
		"bytes":       func(m *readgeneration.Manifest) { m.Bytes++; m.Parts[0].Bytes++ },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			m, obs := fixture()
			mutate(&m)
			obs[0] = readgeneration.ObservedPart{Binding: m.Binding, GenerationID: m.ID, Part: m.Parts[0]}
			got, err := readgeneration.InspectDescriptors(m, obs)
			if err != nil || got.Digest == original.Digest {
				t.Fatalf("changed metadata not committed: %v", err)
			}
		})
	}
}

func TestInclusiveWindowAndLargeValidCounters(t *testing.T) {
	m, o := fixture()
	m.From = "2026-03-02"
	m.To = "2026-04-01"
	m.Sequence = math.MaxInt64
	if _, err := readgeneration.InspectDescriptors(m, o); err != nil {
		t.Fatal("inclusive31-day window rejected", err)
	}
	m.From = "2026-03-01"
	if _, err := readgeneration.InspectDescriptors(m, o); err == nil {
		t.Fatal("32-day window accepted")
	}
	m, o = fixture()
	m.Rows = readgeneration.MaxRows
	m.Bytes = readgeneration.MaxBytes
	m.Parts[0].Rows = m.Rows
	m.Parts[0].Bytes = m.Bytes
	o[0].Part = m.Parts[0]
	if _, err := readgeneration.InspectDescriptors(m, o); err != nil {
		t.Fatal("exact descriptor ceilings rejected", err)
	}
}

func FuzzDescriptorInspection(f *testing.F) {
	f.Add(int64(2), int64(3), uint64(1), []byte{1})
	f.Add(int64(-1), int64(math.MaxInt64), uint64(math.MaxUint64), []byte{})
	f.Fuzz(func(t *testing.T, rows, size int64, seq uint64, payload []byte) {
		m, o := fixture()
		m.Rows = rows
		m.Bytes = size
		m.Sequence = seq
		m.Parts[0].Rows = rows
		m.Parts[0].Bytes = size
		if len(payload) > 0 {
			m.Parts[0].SHA256[0] = payload[0]
		}
		o[0].Part = m.Parts[0]
		got, err := readgeneration.InspectDescriptors(m, o)
		if err != nil && got != (readgeneration.Inspection{}) {
			t.Fatal("partial inspection on error")
		}
		if err == nil && (rows < 0 || rows > readgeneration.MaxRows || size < 1 || size > readgeneration.MaxBytes || seq == 0 || seq > math.MaxInt64) {
			t.Fatal("bounds bypass")
		}
	})
}
