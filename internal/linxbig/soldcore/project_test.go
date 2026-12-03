package soldcore_test

import (
	"testing"
	"time"

	"github.com/crmf/crmf/internal/linxbig/soldcore"
)

func text(s string) *string { return &s }
func raw() soldcore.Row {
	return soldcore.Row{FilialID: 101, MovmentID: 23, NumLanc: 17, DataHora: "2026-04-30 23:59:59", QuantiUni: 2, PrecoCad: "5.25", ValorTot: text("9.50"), Oper: 2, ES: "S", Apagado: text("N"), Cancelado: text("N")}
}
func TestProjectsConfirmedSoldCoreWithExpectedFilialAndExactSourceProfile(t *testing.T) {
	p, e := soldcore.New(101, "America/Sao_Paulo", checkedShape(t))
	if e != nil {
		t.Fatal(e)
	}
	got, e := p.Project(raw())
	if e != nil || got.Version != soldcore.Version || got.SourceRowKey != "linxbig/movment/101/23" || got.SourceSaleKey != "linxbig/coupon/101/17" || got.When.BusinessDate != "2026-04-30" || got.When.UTC.Format(time.RFC3339) != "2026-05-01T02:59:59Z" || got.Amounts.Quantity != "2.0000" || got.Amounts.Gross != "10.5000" || got.Amounts.Discount != "1.0000" || got.Amounts.Net != "9.5000" {
		t.Fatal("source core projection", got, e)
	}
}
