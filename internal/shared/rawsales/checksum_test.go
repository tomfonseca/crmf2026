package rawsales

import "testing"

func TestRowCRC(t *testing.T) {
	empty, literal := "", `\N`
	typed := [12]*string{}
	for i, s := range []string{"4", "1", "10", "2026-04-01 10:00:00", "1", "-12.30", "", "8", "S", "", "N", "-3"} {
		if i != 6 && i != 9 {
			typed[i] = &s
		}
	}
	for _, tc := range []struct {
		name string
		row  Row
		want uint32
	}{
		{"null", Row{}, 3993313408},
		{"empty", Row{Filial: &empty}, 3330990962},
		{"literal_sentinel", Row{Filial: &literal}, 3993313408},
		{"datetime_negative_decimal", FromCells(typed), 236968170},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := RowCRC(tc.row); got != tc.want {
				t.Fatalf("CRC = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestSumOrderIndependent(t *testing.T) {
	empty := ""
	a, b := Row{}, Row{Filial: &empty}
	want := Checksum{Count: 3, Sum: 11317617778, Xor: 3330990962}
	if Sum([]Row{a, b, a}) != want || Sum([]Row{b, a, a}) != want {
		t.Fatal("sum/xor/count depends on ordering or loses duplicate count")
	}
	if Sum(nil) != (Checksum{}) {
		t.Fatal("nonzero empty checksum")
	}
}
