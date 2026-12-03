//go:build windows

package main

import "testing"

func TestBootstrapModeNeverFallsBackToPreparedMode(t *testing.T) {
	for _, args := range [][]string{
		{"--state", `C:\must-not-open-prepared`, "--bootstrap-state", ""},
		{"--state", "", "--bootstrap-state", `C:\must-not-open-bootstrap`},
		{"--state", `C:\must-not-open-prepared`, "--bootstrap-state", `C:\must-not-open-bootstrap`},
		{"--bootstrap-state", "relative"},
	} {
		// All refusals precede service detection, filesystem/log access and SCM calls.
		if code := updaterService(args); code != 2 {
			t.Fatalf("ambiguous mode accepted: %d", code)
		}
	}
}
