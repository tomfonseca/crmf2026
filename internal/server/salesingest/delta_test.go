package salesingest

import (
	"context"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"testing"
)

func TestDecodeDeltaWindowWatermarkAndIntegrity(t *testing.T) {
	cases := map[string]func(*rawsales.Row){
		"valid overlap below watermark_from": func(r *rawsales.Row) {},
		"wrong filial":                       func(r *rawsales.Row) { r.Filial = text("5") },
		"noncanonical movement":              func(r *rawsales.Row) { r.Movement = text("01") },
		"above watermark":                    func(r *rawsales.Row) { r.Movement = text("11") },
		"outside window":                     func(r *rawsales.Row) { r.LocalTime = text("2026-04-03 00:00:00") },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			row := sourceRow("1")
			change(&row)
			a, b := wire(t, []rawsales.Row{row})
			a.Version = 2
			a.Mode = "delta"
			a.WatermarkFrom = 7
			a.WatermarkTo = 10
			a.WindowTo = "2026-04-02"
			d, e := Decode(context.Background(), 4, a, b)
			if (e == nil) != (name == "valid overlap below watermark_from") {
				t.Fatal(e)
			}
			if e != nil && d.valid {
				t.Fatal("partial result")
			}
		})
	}
	for _, kind := range []string{"hash", "size", "count", "duplicate", "snapshot"} {
		t.Run(kind, func(t *testing.T) {
			rows := []rawsales.Row{sourceRow("1")}
			if kind == "duplicate" {
				rows = append(rows, sourceRow("1"))
			}
			a, b := wire(t, rows)
			a.Version = 2
			a.Mode = "delta"
			a.WatermarkTo = 10
			switch kind {
			case "hash":
				a.SHA256 = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
			case "size":
				a.Size++
			case "count":
				a.RowCount++
			case "snapshot":
				a.Mode = "snapshot"
				a.WatermarkTo = 0
			}
			if _, e := Decode(context.Background(), 4, a, b); e == nil {
				t.Fatal("invalid delta accepted")
			}
		})
	}
}
