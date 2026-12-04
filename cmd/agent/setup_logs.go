package main

import (
	"flag"
	"io"
	"path/filepath"

	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/agent/runlog"
)

// Installer-only precondition, run elevated before setup/service startup.
// Preserve the sibling layout for rollback compatibility; never retrofit ACLs
// or adopt a partial/foreign log directory.
func runSetupLogs(args []string) int {
	fs := flag.NewFlagSet("setup-logs", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	root := fs.String("state", "", "")
	if fs.Parse(args) != nil || fs.NArg() != 0 || !filepath.IsAbs(*root) {
		return 2
	}
	parents, e := privatefs.AcquireParents(*root)
	if e != nil {
		return 1
	}
	defer parents.Close()
	l, e := runlog.Open(runlog.Sidecar(*root), runlog.Agent)
	if e != nil {
		return 1
	}
	if l.Close() != nil {
		return 1
	}
	return 0
}
