package rawbatch

import (
	"context"
	"path/filepath"

	"github.com/crmf/crmf/internal/parquetenvelope"
)

// EnvelopeReceipt means raw bytes conserved AND their framing inspected. It does
// not mean Parquet parsed, row count measured, generation complete or processed.
type EnvelopeReceipt struct {
	Receipt  Receipt
	Envelope parquetenvelope.Inspection
}

// InspectParquetEnvelope revalidates the sealed raw receipt and then reads the
// actual whole private file. It never exports a filesystem path/open handle or
// makes an ObservedPart from unmeasured row counts. The reference must already
// be server-resolved; this function performs no authentication/admission.
// Existing Inspect semantics remain opaque conservation. No orphan adoption,
// repair, replacement, quarantine movement or deletion. Two complete hash passes
// (conservation + framing) are deliberate; callers must budget their I/O/time.
func (s *Store) InspectParquetEnvelope(ctx context.Context, ref Reference) (EnvelopeReceipt, error) {
	zero := EnvelopeReceipt{}
	if s == nil {
		return zero, ErrUnavailable
	}
	receipt, e := s.Inspect(ctx, ref)
	if e != nil {
		return zero, e
	}
	path, e := s.location(ref, false)
	if e != nil {
		return zero, e
	}
	f, e := openPrivate(filepath.Join(path, ref.BatchID.String()+".parquet"), s.limit)
	if e != nil {
		return zero, e
	}
	framing, readErr := parquetenvelope.Inspect(ctx, f, receipt.Data.Size, receipt.Data.SHA256)
	closeErr := f.Close()
	if readErr != nil {
		return zero, readErr
	}
	if closeErr != nil || s.check() != nil {
		return zero, ErrUncertain
	}
	return EnvelopeReceipt{Receipt: receipt, Envelope: framing}, nil
}
