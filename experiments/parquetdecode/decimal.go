package parquetdecode

import (
	"math/big"

	"github.com/apache/arrow-go/v18/parquet/schema"
)

func isDecimal(t Type) bool {
	return t == DecimalInt32 || t == DecimalInt64 || t == DecimalBytes || t == DecimalFixed
}
func validDecimalPolicy(f Field) bool {
	if f.Precision < 1 || f.Precision > 38 || f.Scale < 0 || f.Scale > f.Precision {
		return false
	}
	switch f.Type {
	case DecimalInt32:
		return f.Precision <= 9 && f.MaxValueBytes == 0 && f.TypeLength == 0
	case DecimalInt64:
		return f.Precision <= 18 && f.MaxValueBytes == 0 && f.TypeLength == 0
	case DecimalBytes:
		return f.MaxValueBytes >= 1 && f.MaxValueBytes <= 16 && f.TypeLength == 0
	case DecimalFixed:
		if f.TypeLength < 1 || f.TypeLength > 16 || f.MaxValueBytes != 0 {
			return false
		}
		// A fixed width must be able to represent the FULL declared precision.
		capacity := new(big.Int).Lsh(big.NewInt(1), uint(8*f.TypeLength-1))
		limit := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(f.Precision)), nil)
		return limit.Cmp(capacity) <= 0
	default:
		return false
	}
}
func logicalMatches(c *schema.Column, f Field) bool {
	if !isDecimal(f.Type) {
		return c.LogicalType().IsNone()
	}
	d, ok := c.LogicalType().(schema.DecimalLogicalType)
	return ok && int(d.Precision()) == f.Precision && int(d.Scale()) == f.Scale && (f.Type != DecimalFixed || c.TypeLength() == f.TypeLength)
}

// Scratch big.Ints are private to ONE decoded column. No float/string conversion,
// rescaling/rounding, int64 negation overflow or retained row values.
type decimalValidator struct {
	limit, value, signModulus big.Int
	maxBytes, width           int
}

func newDecimalValidator(f Field) *decimalValidator {
	d := &decimalValidator{maxBytes: f.MaxValueBytes, width: f.TypeLength}
	if d.width > 0 {
		d.maxBytes = d.width
	}
	d.limit.Exp(big.NewInt(10), big.NewInt(int64(f.Precision)), nil)
	return d
}
func (d *decimalValidator) integer(n int64) bool {
	d.value.SetInt64(n)
	return d.value.Abs(&d.value).Cmp(&d.limit) < 0
}

// Parquet byte DECIMAL is SIGNED BIG-ENDIAN twos complement, not unsigned or
// little endian. Bound lengths before every big.Int operation/allocation.
func (d *decimalValidator) bytes(b []byte) bool {
	if len(b) < 1 || len(b) > d.maxBytes || (d.width > 0 && len(b) != d.width) {
		return false
	}
	d.value.SetBytes(b)
	if b[0]&0x80 != 0 {
		d.signModulus.SetInt64(1)
		d.signModulus.Lsh(&d.signModulus, uint(8*len(b)))
		d.value.Sub(&d.value, &d.signModulus)
	}
	return d.value.Abs(&d.value).Cmp(&d.limit) < 0
}
