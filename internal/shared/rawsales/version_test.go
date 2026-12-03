package rawsales

import "testing"

func TestVersionHashVectors(t *testing.T) {
	ptr := func(s string) *string { return &s }
	tests := []struct {
		cells [12]*string
		want  string
	}{
		{[12]*string{}, "15ec7bf0b50732b49f8228e07d24365338f9e3ab994b00af08e5a3bffe55fd8b"},
		{[12]*string{ptr("")}, "21fc3f955c14305ed66b2f6064de082e8447f29048da3ab7c5c01090c1b722ab"},
		{[12]*string{ptr("a"), ptr("bc")}, "aa213abc2f40a57711ce4126fb34b1390cdcedbdeb02699dba7582222c82553f"},
		{[12]*string{ptr("ab"), ptr("c")}, "fb5410c0b070d34ed07d6b891017b8340f4ff902432736c15ce7ebc6e5b38495"},
		{[12]*string{ptr("bc"), ptr("a")}, "bca3dfca7b4d3a56be815118920ecdd3edbf1e8184ecdc135c6872a8e6d98a40"},
	}
	for _, tt := range tests {
		row := FromCells(tt.cells)
		for range 3 {
			if got := VersionHash(row); got != tt.want {
				t.Fatalf("hash=%s want=%s", got, tt.want)
			}
		}
	}
	// Every position is represented, including the last flag/product cells.
	for i := range 12 {
		cells := [12]*string{}
		cells[i] = ptr("")
		if VersionHash(FromCells(cells)) == tests[0].want {
			t.Fatalf("cell %d omitted", i)
		}
	}
}
