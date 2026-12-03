//go:build linux

package rawbatch_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/crmf/crmf/internal/parquetenvelope"
	"github.com/crmf/crmf/internal/rawbatch"
	"github.com/crmf/crmf/internal/testparquet"
)

func TestConservedSyntheticParquetEnvelope(t *testing.T) {
	s, e := rawbatch.NewStore(privateDir(t), 1024)
	if e != nil {
		t.Fatal(e)
	}
	ref := reference()
	b := testparquet.TwoRows()
	receipt, e := s.Put(context.Background(), ref, descriptor(b), bytes.NewReader(b))
	if e != nil {
		t.Fatal(e)
	}
	got, e := s.InspectParquetEnvelope(context.Background(), ref)
	if e != nil || got.Receipt != receipt || got.Envelope.Bytes != 277 || got.Envelope.FooterBytes != 188 || got.Envelope.SHA256 != testparquet.TwoRowsSHA256 {
		t.Fatalf("conserved file envelope: %+v %v", got, e)
	}
}

func TestOpaqueConservationDoesNotImplyParquetEnvelope(t *testing.T) {
	root := privateDir(t)
	s, e := rawbatch.NewStore(root, 1024)
	if e != nil {
		t.Fatal(e)
	}
	ref := reference()
	b := []byte("synthetic opaque bytes, not Parquet")
	r, e := s.Put(context.Background(), ref, descriptor(b), bytes.NewReader(b))
	if e != nil {
		t.Fatal(e)
	}
	got, e := s.InspectParquetEnvelope(context.Background(), ref)
	if !errors.Is(e, parquetenvelope.ErrInvalid) || got != (rawbatch.EnvelopeReceipt{}) {
		t.Fatal("opaque data upgraded to framed Parquet", got, e)
	}
	after, e := s.Inspect(context.Background(), ref)
	if e != nil || after != r {
		t.Fatal("framing failure changed conserved receipt", after, e)
	}
	data, e := os.ReadFile(filepath.Join(root, ref.TenantID.String(), ref.StoreID.String(), ref.BatchID.String()+".parquet"))
	if e != nil || !bytes.Equal(data, b) {
		t.Fatal("invalid raw moved/deleted/repaired", e)
	}
}

func TestEnvelopeInspectionPreservesBindingAndCorruptEvidence(t *testing.T) {
	root := privateDir(t)
	s, e := rawbatch.NewStore(root, 1024)
	if e != nil {
		t.Fatal(e)
	}
	ref := reference()
	b := testparquet.TwoRows()
	if _, e = s.Put(context.Background(), ref, descriptor(b), bytes.NewReader(b)); e != nil {
		t.Fatal(e)
	}
	foreign := ref
	foreign.DeviceID = reference().DeviceID
	if got, e := s.InspectParquetEnvelope(context.Background(), foreign); !errors.Is(e, rawbatch.ErrConflict) || got != (rawbatch.EnvelopeReceipt{}) {
		t.Fatal("foreign device accepted", got, e)
	}
	foreign = ref
	foreign.TenantID = reference().TenantID
	if got, e := s.InspectParquetEnvelope(context.Background(), foreign); !errors.Is(e, rawbatch.ErrNotFound) || got != (rawbatch.EnvelopeReceipt{}) {
		t.Fatal("foreign namespace accepted", got, e)
	}
	path := filepath.Join(root, ref.TenantID.String(), ref.StoreID.String(), ref.BatchID.String()+".parquet")
	// Deliberately damage only this test-owned scratch file, preserving PAR1 magic.
	b[30] ^= 0xff
	if e := os.Chmod(path, 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(path, b, 0400); e != nil {
		t.Fatal(e)
	}
	if e := os.Chmod(path, 0400); e != nil {
		t.Fatal(e)
	}
	if got, e := s.InspectParquetEnvelope(context.Background(), ref); !errors.Is(e, rawbatch.ErrUncertain) || got != (rawbatch.EnvelopeReceipt{}) {
		t.Fatal("corrupt raw silently adopted", got, e)
	}
	data, e := os.ReadFile(path)
	if e != nil || !bytes.Equal(data, b) {
		t.Fatal("corrupt evidence replaced/removed", e)
	}
}
