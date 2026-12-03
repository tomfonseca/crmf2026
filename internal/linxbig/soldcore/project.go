// Package soldcore is a candidate PURE projection of the confirmed Linx sold
// core, not a complete mapper, wire schema, source reader or admission service.
package soldcore

import (
	"errors"
	"regexp"
	"strconv"

	"github.com/crmf/crmf/internal/salesbatch"
	"github.com/crmf/crmf/internal/storetime"
)

const Version = "linxbig-sold-core/v1"

var (
	ErrConfiguration  = errors.New("linx sold core configuration unavailable")
	ErrStore          = errors.New("linx sold core source store mismatch")
	ErrOutsideProfile = errors.New("linx row outside sold core profile; preserve source")
	ErrSource         = errors.New("linx sold core source values invalid or unavailable")
)

// Row is a restricted typed INPUT, not a schema/decoder/driver validation proof.
// Private observed metadata: signed INT filial/quantity, BIGINT movement/coupon,
// DATETIME(0), DECIMAL(11,2) list price and nullable DECIMAL(11,2) net. Flag NULLs
// are retained. A real adapter must verify metadata/ranges BEFORE construction.
// No customer, seller/cashier, product/group/cost or destination selectors here.
type Row struct {
	FilialID           int32
	MovmentID, NumLanc int64
	DataHora           string
	QuantiUni          int32
	PrecoCad           string
	ValorTot           *string
	Oper               int8
	ES                 string
	Apagado, Cancelado *string
}

// Candidate deliberately is NOT salesbatch.Item: unresolved identity/dimensions
// and source states must not be silently filled to make a canonical fact.
type Candidate struct {
	Version                     string
	SourceShapeSHA256           string // Validated declaration fingerprint, NOT source attestation.
	SourceRowKey, SourceSaleKey string
	When                        storetime.Resolved
	Amounts                     salesbatch.Amounts
}

type Projector struct {
	filial      int32
	clock       *storetime.Parser
	shapeSHA256 string
}

// New receives an EXPLICIT expected source filial from trusted configuration,
// not the row/upload. No default, lookup, pairing, live authorization or I/O.
// All signed source IDs are representable; zero/negative are not rewritten.
// Shape MUST have passed CheckMetadata. This checks a declaration, not a live
// catalog/session or permission. Future adapter must supply actual fresh metadata.
func New(expectedFilial int32, timezone string, shape CheckedShape) (*Projector, error) {
	if !shape.checked {
		return nil, ErrShape
	}
	clock, e := storetime.New(timezone)
	if e != nil {
		return nil, ErrConfiguration
	}
	return &Projector{filial: expectedFilial, clock: clock, shapeSHA256: shape.SHA256()}, nil
}

var decimal11_2 = regexp.MustCompile(`^-?(0|[1-9][0-9]{0,8})\.[0-9]{2}$`)

func validSourceDecimal(s string) bool { return len(s) <= 13 && decimal11_2.MatchString(s) }

// Project requires the EXACT uppercase investigated predicate. Any other state
// is an ERROR, not an empty success, known non-sale, cancelled/returned record or
// permission to drop it and seal coverage. Caller keeps the original raw row.
// It does not read/write external state, generate IDs or select a destination.
func (p *Projector) Project(row Row) (Candidate, error) {
	if p == nil || p.clock == nil || p.shapeSHA256 == "" {
		return Candidate{}, ErrConfiguration
	}
	if row.FilialID != p.filial {
		return Candidate{}, ErrStore
	}
	if (row.Oper != 2 && row.Oper != 3) || row.ES != "S" || row.Apagado == nil || *row.Apagado != "N" || row.Cancelado == nil || *row.Cancelado != "N" {
		return Candidate{}, ErrOutsideProfile
	}
	if row.ValorTot == nil || !validSourceDecimal(row.PrecoCad) || !validSourceDecimal(*row.ValorTot) {
		return Candidate{}, ErrSource
	}
	when, e := p.clock.Resolve(row.DataHora)
	if e != nil {
		return Candidate{}, e
	}
	amounts, e := salesbatch.DeriveAmounts(salesbatch.AmountInputs{Quantity: strconv.FormatInt(int64(row.QuantiUni), 10), UnitListPrice: row.PrecoCad, Net: *row.ValorTot})
	if e != nil {
		return Candidate{}, e
	}
	filial := strconv.FormatInt(int64(p.filial), 10)
	return Candidate{Version: Version, SourceShapeSHA256: p.shapeSHA256, SourceRowKey: "linxbig/movment/" + filial + "/" + strconv.FormatInt(row.MovmentID, 10), SourceSaleKey: "linxbig/coupon/" + filial + "/" + strconv.FormatInt(row.NumLanc, 10), When: when, Amounts: amounts}, nil
}
