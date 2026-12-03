// Package soldmap maps ONLY the evidenced Linx sold subset plus source product
// reference into canonical Items. Other states remain errors, not dropped rows.
package soldmap

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	"github.com/crmf/crmf/internal/linxbig/soldcore"
	"github.com/crmf/crmf/internal/salesbatch"
)

const Version = "linxbig-sold-map/v1"

var (
	ErrMetadata = errors.New("linx sold mapper metadata outside selected source profile")
	ErrProduct  = errors.New("linx sold mapper product reference invalid")
)

type Mapped struct {
	Item                                        salesbatch.Item
	Version, SourceShapeSHA256, TimeRulesSHA256 string
}
type Mapper struct {
	core                *soldcore.Projector
	filial, shapeSHA256 string
}

// New checks the DECLARED twelve-column projection (core11+produto_id signed
// INT NOTNULL) without broadening the core/wire schema. Trusted caller must check
// the actual catalog/capture and binding. No source I/O/identity/admission proof.
func New(expectedFilial int32, timezone string, metadata soldcore.SourceMetadata) (*Mapper, error) {
	if len(metadata.Columns) != 12 {
		return nil, ErrMetadata
	}
	coreMetadata := soldcore.SourceMetadata{Database: metadata.Database, Table: metadata.Table, PrimaryKey: metadata.PrimaryKey}
	found := false
	for _, c := range metadata.Columns {
		if c.Name == "produto_id" {
			if found || c.SQLType != "int(11)" || c.Nullable != "NO" {
				return nil, ErrMetadata
			}
			found = true
		} else {
			coreMetadata.Columns = append(coreMetadata.Columns, c)
		}
	}
	if !found {
		return nil, ErrMetadata
	}
	shape, e := soldcore.CheckMetadata(coreMetadata)
	if e != nil {
		return nil, ErrMetadata
	}
	core, e := soldcore.New(expectedFilial, timezone, shape)
	if e != nil {
		return nil, e
	}
	digestBytes, e := hex.DecodeString(shape.SHA256())
	if e != nil {
		return nil, ErrMetadata
	}
	// Domain-separated declaration fingerprint: core profile + exact extension.
	payload := append([]byte("CRMF/"+Version+"\x00"), digestBytes...)
	payload = append(payload, []byte("\x00produto_id\x00int(11)\x00NO\x00")...)
	digest := sha256.Sum256(payload)
	return &Mapper{core: core, filial: strconv.FormatInt(int64(expectedFilial), 10), shapeSHA256: hex.EncodeToString(digest[:])}, nil
}

// MapValues preserves source product identity, never creates/resolves a catalog
// dimension or destination UUID. Explicit zero/negative source IDs are retained,
// not treated as NULL, missing catalog entries, or permission to create products.
// Seller/group are UNKNOWN nil until separately homologated; no inference from
// source user/cashier/current product-group or signed amount. Only confirmed sold
// predicate produces Status sold; other states propagate zero+error. No I/O,
// quarantine persistence, facts/load/retry, row dedupe or coverage authority.
func (p *Mapper) MapValues(names []string, values []*string) (Mapped, error) {
	if p == nil || p.core == nil || p.shapeSHA256 == "" {
		return Mapped{}, soldcore.ErrConfiguration
	}
	if len(names) != 12 || len(values) != 12 {
		return Mapped{}, soldcore.ErrValues
	}
	coreNames := make([]string, 0, 11)
	coreValues := make([]*string, 0, 11)
	var product *string
	found := false
	for i, n := range names {
		if n == "produto_id" {
			if found {
				return Mapped{}, soldcore.ErrValues
			}
			found = true
			product = values[i]
		} else {
			coreNames = append(coreNames, n)
			coreValues = append(coreValues, values[i])
		}
	}
	if !found {
		return Mapped{}, soldcore.ErrValues
	}
	c, e := p.core.ProjectValues(coreNames, coreValues)
	if e != nil {
		return Mapped{}, e
	}
	if product == nil || len(*product) == 0 || len(*product) > 11 {
		return Mapped{}, ErrProduct
	}
	id, e := strconv.ParseInt(*product, 10, 32)
	if e != nil || strconv.FormatInt(id, 10) != *product {
		return Mapped{}, ErrProduct
	}
	item := salesbatch.Item{RowKey: c.SourceRowKey, SaleKey: c.SourceSaleKey, ProductID: "linxbig/product/" + p.filial + "/" + *product, Day: c.When.BusinessDate, SoldAt: c.When.UTC.Format(time.RFC3339), Quantity: c.Amounts.Quantity, Gross: c.Amounts.Gross, Discount: c.Amounts.Discount, Net: c.Amounts.Net, Status: "sold"}
	return Mapped{Item: item, Version: Version, SourceShapeSHA256: p.shapeSHA256, TimeRulesSHA256: c.When.RulesSHA256}, nil
}
