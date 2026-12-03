// Package rawsales defines the bounded textual Parquet projection shared by
// the assisted connector and prototype central processor. SQL NULL stays nil.
package rawsales

const Format = "linxbig-raw-text-local/v1"
const MaxRows = 1000
const MaxFileBytes int64 = 4 << 20

type Row struct {
	Filial    *string `parquet:"filial_id"`
	Movement  *string `parquet:"movment_id"`
	Coupon    *string `parquet:"numlanc"`
	LocalTime *string `parquet:"data_hora"`
	Quantity  *string `parquet:"quanti_uni"`
	BasePrice *string `parquet:"preco_cad"`
	Net       *string `parquet:"valor_tot"`
	Operation *string `parquet:"oper"`
	ES        *string `parquet:"E_S"`
	Deleted   *string `parquet:"apagado"`
	Cancelled *string `parquet:"cancelado"`
	Product   *string `parquet:"produto_id"`
}

func FromCells(v [12]*string) Row {
	return Row{v[0], v[1], v[2], v[3], v[4], v[5], v[6], v[7], v[8], v[9], v[10], v[11]}
}
func (r Row) Cells() [12]*string {
	return [12]*string{r.Filial, r.Movement, r.Coupon, r.LocalTime, r.Quantity, r.BasePrice, r.Net, r.Operation, r.ES, r.Deleted, r.Cancelled, r.Product}
}
