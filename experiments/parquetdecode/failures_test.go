package parquetdecode_test

import (
	"context"
	"errors"
	"io"
	"os"
	"testing"

	"github.com/crmf/crmf/experiments/parquetdecode"
	"github.com/crmf/crmf/internal/testparquet"
)

func TestNormalProcessRefusesUntrustedParsing(t *testing.T) {
	if os.Getenv("CRMF_PARQUET_DECODE_EXPERIMENT") == "1" {
		t.Skip("normal-process refusal runs outside fixture")
	}
	got, e := parquetdecode.Inspect(context.Background(), panicReader{}, 277, testparquet.TwoRowsSHA256, policy())
	if !errors.Is(e, parquetdecode.ErrUnavailable) || got != (parquetdecode.Result{}) {
		t.Fatal("normal process admitted parsing", got, e)
	}
}

func TestWrongResourceProfileRefusesBeforeReading(t *testing.T) {
	if os.Getenv("CRMF_PARQUET_EXPECT_REJECT") != "1" {
		t.Skip("negative resource profile not requested")
	}
	got, e := parquetdecode.Inspect(context.Background(), panicReader{}, 277, testparquet.TwoRowsSHA256, policy())
	if !errors.Is(e, parquetdecode.ErrUnavailable) || got != (parquetdecode.Result{}) {
		t.Fatal("environment flag bypassed actual resource checks", got, e)
	}
}

type failedAfterEnvelope struct {
	reads        int
	pastEnvelope bool
}

func (r *failedAfterEnvelope) ReadAt(p []byte, off int64) (int, error) {
	r.reads++
	if r.pastEnvelope {
		return 0, errors.New("synthetic private I/O details must not escape")
	}
	b := testparquet.TwoRows()
	if off >= int64(len(b)) {
		r.pastEnvelope = true
		return 0, io.EOF
	}
	n := copy(p, b[off:])
	return n, nil
}
func TestReadErrorsReturnZeroAndSanitizedFailure(t *testing.T) {
	fixture(t)
	r := &failedAfterEnvelope{}
	got, e := parquetdecode.Inspect(context.Background(), r, 277, testparquet.TwoRowsSHA256, policy())
	if e != parquetdecode.ErrUnavailable || got != (parquetdecode.Result{}) || r.reads != 3 {
		t.Fatal("read failure leaked result/details", got, e)
	}
}
