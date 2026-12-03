package soldcore

import (
	"errors"
	"strconv"
	"unicode/utf8"
)

var ErrValues = errors.New("linx source values invalid or unavailable; preserve original row")

// ProjectValues binds exactly the selected named source cells, before narrowing
// integers or building Row. This is an INTERNAL textual adapter, not JSON/wire,
// actual SQL reader, Parquet decoder or source-identity/metadata freshness proof.
// SQL NULL is nil, NEVER the string "NULL". Caller holds inputs immutable until
// return. No retained cells or slices, skipped rows, partial Candidate or I/O.
func (p *Projector) ProjectValues(names []string, values []*string) (Candidate, error) {
	if p == nil || p.clock == nil || p.shapeSHA256 == "" {
		return Candidate{}, ErrConfiguration
	}
	row, e := sourceValuesRow(p.filial, names, values)
	if e != nil {
		return Candidate{}, e
	}
	return p.Project(row)
}
func sourceInt(s *string, bits int) (int64, error) {
	if s == nil || len(*s) == 0 || len(*s) > 20 {
		return 0, ErrValues
	}
	n, e := strconv.ParseInt(*s, 10, bits)
	if e != nil || strconv.FormatInt(n, 10) != *s {
		return 0, ErrValues
	}
	return n, nil
}
func sourceChar(s *string, nullable bool) (*string, error) {
	if s == nil {
		if nullable {
			return nil, nil
		}
		return nil, ErrValues
	}
	if len(*s) > 4 || !utf8.ValidString(*s) || utf8.RuneCountInString(*s) != 1 {
		return nil, ErrValues
	}
	copyValue := *s
	return &copyValue, nil
}
func sourceValuesRow(expectedFilial int32, names []string, values []*string) (Row, error) {
	if len(names) != len(selectedShape) || len(values) != len(selectedShape) {
		return Row{}, ErrValues
	}
	cells := make(map[string]*string, len(selectedShape))
	for i, name := range names {
		if len(name) > 64 {
			return Row{}, ErrValues
		}
		if _, duplicate := cells[name]; duplicate {
			return Row{}, ErrValues
		}
		known := false
		for _, c := range selectedShape {
			if name == c.Name {
				known = true
				break
			}
		}
		if !known {
			return Row{}, ErrValues
		}
		cells[name] = values[i]
	}
	filial, e := sourceInt(cells["filial_id"], 32)
	if e != nil {
		return Row{}, e
	}
	if filial != int64(expectedFilial) {
		return Row{}, ErrStore
	}
	movement, e := sourceInt(cells["movment_id"], 64)
	if e != nil {
		return Row{}, e
	}
	coupon, e := sourceInt(cells["numlanc"], 64)
	if e != nil {
		return Row{}, e
	}
	quantity, e := sourceInt(cells["quanti_uni"], 32)
	if e != nil {
		return Row{}, e
	}
	operation, e := sourceInt(cells["oper"], 8)
	if e != nil {
		return Row{}, e
	}
	date, price, net := cells["data_hora"], cells["preco_cad"], cells["valor_tot"]
	if date == nil || len(*date) != 19 || price == nil || !validSourceDecimal(*price) || (net != nil && !validSourceDecimal(*net)) {
		return Row{}, ErrValues
	}
	es, e := sourceChar(cells["E_S"], false)
	if e != nil {
		return Row{}, e
	}
	deleted, e := sourceChar(cells["apagado"], true)
	if e != nil {
		return Row{}, e
	}
	cancelled, e := sourceChar(cells["cancelado"], true)
	if e != nil {
		return Row{}, e
	}
	var netCopy *string
	if net != nil {
		v := *net
		netCopy = &v
	}
	return Row{FilialID: int32(filial), MovmentID: movement, NumLanc: coupon, QuantiUni: int32(quantity), Oper: int8(operation), DataHora: *date, PrecoCad: *price, ValorTot: netCopy, ES: *es, Apagado: deleted, Cancelado: cancelled}, nil
}
