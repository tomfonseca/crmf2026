// Native LAB inspection entry only: no CLR/WPF startup, extraction or elevation.
// A production launcher and protected staging/worker handoff are NOT implemented.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/crmf/crmf/internal/setupbundle"
)

// Populated only by the private build's generated embedded-payload source.
// No adjacent payload/manifest/configuration or fallback is consulted.
var payload fs.FS
var pins []setupbundle.Entry

func run(args []string, out, diagnostic io.Writer) int {
	if len(args) != 1 || args[0] != "--inspect-bundle" {
		_, _ = fmt.Fprintln(diagnostic, "LAB inspection only; no elevation or worker execution. Preserve original installation.")
		return 2
	}
	report, err := setupbundle.Verify(payload, pins)
	if err != nil {
		_, _ = fmt.Fprintln(diagnostic, setupbundle.ErrBundle)
		return 1
	}
	result := struct {
		setupbundle.Report
		ManagedExecution    bool `json:"managed_execution"`
		ElevationRequested  bool `json:"elevation_requested"`
		OperationalApproved bool `json:"operational_approved"`
		CustodyAccepted     bool `json:"custody_accepted"`
	}{Report: report}
	if json.NewEncoder(out).Encode(result) != nil {
		return 1
	}
	return 0
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
