package main

import "testing"

func TestNoSignerSelectorsOrUnconfiguredAdmission(t *testing.T) {
	for _, args := range [][]string{nil, {"--pin", "a"}, {"--file"}, {"--file", `C:\absent-public-fixture.exe`, "--force"}} {
		if run(args) != 2 {
			t.Fatal("selector/shape accepted")
		}
	}
	if run([]string{"--file", `C:\absent-public-fixture.exe`}) != 1 {
		t.Fatal("empty compiled publisher became admission")
	}
}
