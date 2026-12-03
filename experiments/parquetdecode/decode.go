// Package parquetdecode is an EXPERIMENTAL nested module, not a production
// mapper/worker. Never import it into the API. Only isolated, resource-bounded
// Linux test workers are admitted. All fixtures are synthetic.
package parquetdecode

import (
	"context"
	"errors"
	"io"
	"regexp"
	"strconv"
	"time"

	"github.com/apache/arrow-go/v18/arrow/memory"
	"github.com/apache/arrow-go/v18/parquet"
	"github.com/apache/arrow-go/v18/parquet/compress"
	"github.com/apache/arrow-go/v18/parquet/file"
	"github.com/crmf/crmf/internal/parquetenvelope"
)

type Type string

const (
	Int64        Type = "int64"
	Int32        Type = "int32"
	Boolean      Type = "boolean"
	Bytes        Type = "bytes"
	DecimalInt32 Type = "decimal_int32"
	DecimalInt64 Type = "decimal_int64"
	DecimalBytes Type = "decimal_bytes"
	DecimalFixed Type = "decimal_fixed"
)

type Field struct {
	Name          string
	Type          Type
	Nullable      bool
	MaxValueBytes int
	// Trusted DECIMAL schema policy. Zero for non-decimal columns.
	Precision, Scale int
	TypeLength       int // Required exact width1..16 for DECIMAL FIXED_LEN_BYTE_ARRAY only.
}

// Result counts decoded physical rows of approved flat columns, NOT mapped
// sales, unique business keys, source coverage or authenticated ObservedParts.
type Result struct {
	Rows               int64
	Columns, RowGroups int
	Bytes              int64
	SHA256             string
}

var ErrInvalid = errors.New("experimental Parquet payload invalid")
var ErrUnavailable = errors.New("experimental Parquet decode unavailable")

const (
	MaxRows      = 1_000_000
	MaxFields    = 16
	MaxRowGroups = 32
	BatchSize    = 128
)

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// Inspect has no writes/retries/retained input or paths. Schema MUST be trusted
// server-side policy, not supplied by an uploader. Only approved flat primitive
// columns (plain or explicit bounded DECIMAL) are supported, NOT a Linx schema.
// External process limits remain mandatory: footer parsing happens inside a
// third-party library BEFORE semantic schema checks. Recover cannot catch OOM.
func Inspect(ctx context.Context, src io.ReaderAt, size int64, hash string, fields []Field) (Result, error) {
	return inspect(ctx, src, size, hash, fields, MaxRows, nil)
}

func inspect(ctx context.Context, src io.ReaderAt, size int64, hash string, fields []Field, rowLimit int64, collector *rowCollector) (out Result, err error) {
	defer func() {
		if recover() != nil {
			out = Result{}
			err = ErrInvalid
		}
	}()
	if ctx.Err() != nil || !isolatedWorker() {
		return Result{}, ErrUnavailable
	}
	if !validPolicy(fields) {
		return Result{}, ErrInvalid
	}
	bounded, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	defer func() {
		if bounded.Err() != nil {
			out = Result{}
			err = ErrUnavailable
		}
	}()
	envelope, e := parquetenvelope.Inspect(bounded, src, size, hash)
	if e != nil {
		if errors.Is(e, parquetenvelope.ErrUnavailable) {
			return Result{}, ErrUnavailable
		}
		return Result{}, ErrInvalid
	}
	props := parquet.NewReaderProperties(memory.NewGoAllocator())
	props.BufferedStreamEnabled = true
	props.MaxCompressedPageSize = 1 << 20
	props.MaxUncompressedPageSize = 4 << 20
	source := &budgetReader{ctx: bounded, src: src, left: 4*size + (1 << 20)}
	defer func() {
		if source.failed {
			out = Result{}
			err = ErrUnavailable
		}
	}()
	reader, e := file.NewParquetReader(io.NewSectionReader(source, 0, size), file.WithReadProps(props))
	if e != nil {
		return Result{}, ErrInvalid
	}
	defer func() {
		if reader.Close() != nil {
			out = Result{}
			err = ErrUnavailable
		}
	}()
	meta := reader.MetaData()
	if meta.NumRows < 0 || meta.NumRows > rowLimit || reader.NumRowGroups() > MaxRowGroups || meta.Schema.NumColumns() != len(fields) || meta.NumSchemaElements() != len(fields)+1 || meta.GetEncryptionAlgorithm() != nil {
		return Result{}, ErrInvalid
	}
	for i, f := range fields {
		c := meta.Schema.Column(i)
		def := int16(0)
		if f.Nullable {
			def = 1
		}
		if c.Name() != f.Name || c.Path() != f.Name || c.MaxDefinitionLevel() != def || c.MaxRepetitionLevel() != 0 || c.PhysicalType() != physical(f.Type) || !logicalMatches(c, f) {
			return Result{}, ErrInvalid
		}
	}
	type span struct{ start, end int64 }
	var spans []span
	var total, uncompressed int64
	for g := 0; g < reader.NumRowGroups(); g++ {
		if bounded.Err() != nil {
			return Result{}, ErrUnavailable
		}
		rg := reader.RowGroup(g)
		md := rg.MetaData()
		rows := md.NumRows()
		if md.NumColumns() != len(fields) || rows < 1 || rows > rowLimit-total {
			return Result{}, ErrInvalid
		}
		base := int(total)
		if collector != nil {
			if e := collector.addRows(int(rows), len(fields)); e != nil {
				return Result{}, e
			}
		}
		for i, f := range fields {
			cm, e := md.ColumnChunk(i)
			if e != nil {
				return Result{}, ErrInvalid
			}
			if cm.PathInSchema().String() != f.Name || cm.Type() != physical(f.Type) || cm.FilePath() != "" || cm.NumValues() != rows || cm.TotalCompressedSize() < 1 || cm.TotalCompressedSize() > size || cm.TotalUncompressedSize() < 1 || cm.TotalUncompressedSize() > 8<<20 || uncompressed > (32<<20)-cm.TotalUncompressedSize() {
				return Result{}, ErrInvalid
			}
			uncompressed += cm.TotalUncompressedSize()
			codec := cm.Compression()
			if codec != compress.Codecs.Uncompressed && codec != compress.Codecs.Snappy && codec != compress.Codecs.Gzip && codec != compress.Codecs.Zstd {
				return Result{}, ErrInvalid
			}
			start := cm.DataPageOffset()
			if cm.HasDictionaryPage() {
				if cm.DictionaryPageOffset() < 4 || cm.DictionaryPageOffset() > start {
					return Result{}, ErrInvalid
				}
				start = cm.DictionaryPageOffset()
			}
			dataEnd := size - envelope.FooterBytes - 8
			if start < 4 || start > dataEnd || cm.TotalCompressedSize() > dataEnd-start {
				return Result{}, ErrInvalid
			}
			end := start + cm.TotalCompressedSize()
			for _, previous := range spans {
				if start < previous.end && previous.start < end {
					return Result{}, ErrInvalid
				}
			}
			spans = append(spans, span{start, end})
			c, e := rg.Column(i)
			if e != nil {
				return Result{}, ErrInvalid
			}
			var emit func(int64, string, bool) error
			if collector != nil {
				emit = func(row int64, value string, present bool) error {
					return collector.put(base+int(row), i, value, present)
				}
			}
			n, e := decodeColumn(bounded, c, f, emit)
			if e != nil {
				return Result{}, e
			}
			if n != rows {
				return Result{}, ErrInvalid
			}
		}
		total += rows
	}
	if total != meta.NumRows {
		return Result{}, ErrInvalid
	}
	if bounded.Err() != nil || source.failed {
		return Result{}, ErrUnavailable
	}
	return Result{Rows: total, Columns: len(fields), RowGroups: reader.NumRowGroups(), Bytes: envelope.Bytes, SHA256: envelope.SHA256}, nil
}

func validPolicy(fields []Field) bool {
	if len(fields) < 1 || len(fields) > MaxFields {
		return false
	}
	seen := map[string]bool{}
	for _, f := range fields {
		if !namePattern.MatchString(f.Name) || seen[f.Name] {
			return false
		}
		seen[f.Name] = true
		if isDecimal(f.Type) {
			if !validDecimalPolicy(f) {
				return false
			}
			continue
		}
		if f.Precision != 0 || f.Scale != 0 || f.TypeLength != 0 {
			return false
		}
		switch f.Type {
		case Int64, Int32, Boolean:
			if f.MaxValueBytes != 0 {
				return false
			}
		case Bytes:
			if f.MaxValueBytes < 1 || f.MaxValueBytes > 4096 {
				return false
			}
		default:
			return false
		}
	}
	return true
}
func physical(t Type) parquet.Type {
	switch t {
	case Int64, DecimalInt64:
		return parquet.Types.Int64
	case Int32, DecimalInt32:
		return parquet.Types.Int32
	case Boolean:
		return parquet.Types.Boolean
	case DecimalFixed:
		return parquet.Types.FixedLenByteArray
	default:
		return parquet.Types.ByteArray
	}
}

func decodeColumn(ctx context.Context, c file.ColumnChunkReader, f Field, emit func(int64, string, bool) error) (int64, error) {
	var defs, reps [BatchSize]int16
	var ints [BatchSize]int64
	var small [BatchSize]int32
	var flags [BatchSize]bool
	var blobs [BatchSize]parquet.ByteArray
	var fixed [BatchSize]parquet.FixedLenByteArray
	var total int64
	var decimal *decimalValidator
	if isDecimal(f.Type) {
		decimal = newDecimalValidator(f)
	}
	for c.HasNext() {
		if ctx.Err() != nil {
			return 0, ErrUnavailable
		}
		var rows int64
		var values int
		var e error
		switch v := c.(type) {
		case *file.Int64ColumnChunkReader:
			rows, values, e = v.ReadBatch(BatchSize, ints[:], defs[:], reps[:])
			if values < 0 || values > BatchSize {
				return 0, ErrInvalid
			}
			if decimal != nil {
				for _, n := range ints[:values] {
					if !decimal.integer(n) {
						return 0, ErrInvalid
					}
				}
			}
		case *file.Int32ColumnChunkReader:
			rows, values, e = v.ReadBatch(BatchSize, small[:], defs[:], reps[:])
			if values < 0 || values > BatchSize {
				return 0, ErrInvalid
			}
			if decimal != nil {
				for _, n := range small[:values] {
					if !decimal.integer(int64(n)) {
						return 0, ErrInvalid
					}
				}
			}
		case *file.BooleanColumnChunkReader:
			rows, values, e = v.ReadBatch(BatchSize, flags[:], defs[:], reps[:])
		case *file.ByteArrayColumnChunkReader:
			rows, values, e = v.ReadBatch(BatchSize, blobs[:], defs[:], reps[:])
			if values < 0 || values > BatchSize {
				return 0, ErrInvalid
			}
			for _, b := range blobs[:values] {
				if len(b) > f.MaxValueBytes || (decimal != nil && !decimal.bytes(b)) {
					return 0, ErrInvalid
				}
			}
		case *file.FixedLenByteArrayColumnChunkReader:
			rows, values, e = v.ReadBatch(BatchSize, fixed[:], defs[:], reps[:])
			if values < 0 || values > BatchSize || decimal == nil {
				return 0, ErrInvalid
			}
			for _, b := range fixed[:values] {
				if !decimal.bytes(b) {
					return 0, ErrInvalid
				}
			}
		default:
			return 0, ErrInvalid
		}
		if e != nil || rows < 1 || rows > BatchSize || values < 0 || int64(values) > rows || rows > MaxRows-total {
			return 0, ErrInvalid
		}
		if !f.Nullable && int64(values) != rows {
			return 0, ErrInvalid
		}
		if f.Nullable {
			present := 0
			for _, d := range defs[:rows] {
				if d == 1 {
					present++
				} else if d != 0 {
					return 0, ErrInvalid
				}
			}
			if present != values {
				return 0, ErrInvalid
			}
		}
		if emit != nil {
			index := 0
			for row := int64(0); row < rows; row++ {
				present := !f.Nullable || defs[row] == 1
				value := ""
				if present {
					switch f.Type {
					case Int64:
						value = strconv.FormatInt(ints[index], 10)
					case Int32:
						value = strconv.FormatInt(int64(small[index]), 10)
					case DecimalInt64:
						value = scaledInteger(ints[index], f.Scale)
					case Bytes:
						value = string(blobs[index])
					default:
						return 0, ErrInvalid
					}
					index++
				}
				if e := emit(total+row, value, present); e != nil {
					return 0, e
				}
			}
		}
		clear(blobs[:])
		clear(fixed[:])
		total += rows
	}
	if c.Err() != nil {
		return 0, ErrInvalid
	}
	return total, nil
}

type budgetReader struct {
	ctx    context.Context
	src    io.ReaderAt
	left   int64
	failed bool
}

func (r *budgetReader) ReadAt(p []byte, off int64) (int, error) {
	if r.ctx.Err() != nil || int64(len(p)) > r.left {
		r.failed = true
		return 0, ErrUnavailable
	}
	n, e := r.src.ReadAt(p, off)
	if n < 0 || n > len(p) {
		r.failed = true
		return 0, ErrUnavailable
	}
	r.left -= int64(n)
	if e != nil && !errors.Is(e, io.EOF) {
		r.failed = true
	}
	return n, e
}
