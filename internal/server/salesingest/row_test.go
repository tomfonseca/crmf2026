package salesingest

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/shared/rawsales"
)

func TestMapRowMatchesDecode(t *testing.T) {
	tests := map[string]func(*rawsales.Row){
		"sold":                  func(*rawsales.Row) {},
		"operation 3":           func(r *rawsales.Row) { r.Operation = text("3") },
		"cancelled":             func(r *rawsales.Row) { r.Cancelled = text("S"); r.Net = nil },
		"deleted":               func(r *rawsales.Row) { r.Deleted = text("S") },
		"outside operation":     func(r *rawsales.Row) { r.Operation = text("1") },
		"null flag":             func(r *rawsales.Row) { r.Cancelled = nil },
		"wrong filial":          func(r *rawsales.Row) { r.Filial = text("5") },
		"noncanonical movement": func(r *rawsales.Row) { r.Movement = text("01") },
		"missing product":       func(r *rawsales.Row) { r.Product = nil },
		"invalid date":          func(r *rawsales.Row) { r.LocalTime = text("2026-02-30 12:00:00") },
		"invalid net":           func(r *rawsales.Row) { r.Net = text("18,00") },
		"oversized":             func(r *rawsales.Row) { r.ES = text(strings.Repeat("S", 129)) },
	}
	mapper, err := newRowMapper(4)
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range tests {
		t.Run(name, func(t *testing.T) {
			row := sourceRow("1")
			change(&row)
			mapped, mapErr := mapper.mapRow(row)
			a, b := wire(t, []rawsales.Row{row})
			decoded, decodeErr := Decode(context.Background(), 4, a, b)
			if (mapErr == nil) != (decodeErr == nil) {
				t.Fatalf("map=%v decode=%v", mapErr, decodeErr)
			}
			if mapErr != nil {
				return
			}
			if mapped.sold {
				if len(decoded.items) != 1 || !reflect.DeepEqual(mapped.item, decoded.items[0]) {
					t.Fatal("different projection")
				}
			} else if len(decoded.items) != 0 {
				t.Fatal("outside row mapped")
			}
		})
	}
}
