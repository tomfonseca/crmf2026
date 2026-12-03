package soldcore_test

import (
	"github.com/crmf/crmf/internal/linxbig/soldcore"
	"testing"
)

func sourceValues() ([]string, []*string) {
	return []string{"filial_id", "movment_id", "numlanc", "data_hora", "quanti_uni", "preco_cad", "valor_tot", "oper", "E_S", "apagado", "cancelado"}, []*string{text("101"), text("23"), text("17"), text("2026-04-30 23:59:59"), text("2"), text("5.25"), text("9.50"), text("2"), text("S"), text("N"), text("N")}
}
func TestSourceValuesBindNamesAndMapWithoutLossOrPositionalGuessing(t *testing.T) {
	p := projector(t)
	names, values := sourceValues()
	got, e := p.ProjectValues(names, values)
	want, we := p.Project(raw())
	if e != nil || we != nil || got != want {
		t.Fatal("source values did not compose into same mapped core", e, we)
	}
	names[0], names[8] = names[8], names[0]
	values[0], values[8] = values[8], values[0]
	reordered, e := p.ProjectValues(names, values)
	if e != nil || reordered != want {
		t.Fatal("column order guessed instead of names", e)
	}
	values[6] = text("0.00")
	if got.Amounts.Net != "9.5000" {
		t.Fatal("retained mutable input pointer")
	}
	var zero *soldcore.Projector
	bad, e := zero.ProjectValues(names, values)
	if e != soldcore.ErrConfiguration || bad != (soldcore.Candidate{}) {
		t.Fatal("nil projector accepted source values", e)
	}
}
