package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/crmf/crmf/internal/agent/spool"
)

func TestAssistedRecoveryCLIOnPrivateFiles(t *testing.T) {
	root := filepath.Join(t.TempDir(), "spool")
	s, e := spool.Create(t.Context(), root, 4)
	if e != nil {
		t.Fatal(e)
	}
	lot, e := s.Begin(t.Context(), "2026-04-01")
	if e != nil || lot.Stop() != nil || s.Close() != nil {
		t.Fatal("fixture")
	}
	deps := dependencies{inspect: inspectLocal, abandon: abandonLocal}
	var out, errOut bytes.Buffer
	inspectArgs := []string{"spool-inspect", "--spool", root, "--source-store", "4"}
	if run(t.Context(), inspectArgs, &out, &errOut, deps) != 0 {
		t.Fatal("inspect command failed")
	}
	var observed spool.Inspection
	if json.Unmarshal(out.Bytes(), &observed) != nil || len(observed.Lots) != 1 || observed.Lots[0].State != "reading" {
		t.Fatal("inspection output")
	}
	pending := observed.Lots[0]
	out.Reset()
	errOut.Reset()
	args := []string{"spool-abandon", "--spool", root, "--source-store", "4", "--local-id", pending.ID, "--inspection-sha256", pending.AbandonToken, "--confirm-preserve"}
	if run(t.Context(), args, &out, &errOut, deps) != 0 {
		t.Fatal("abandon command failed")
	}
	out.Reset()
	errOut.Reset()
	if run(t.Context(), inspectArgs, &out, &errOut, deps) != 0 || json.Unmarshal(out.Bytes(), &observed) != nil || len(observed.Lots) != 1 || observed.Lots[0].State != "abandoned" || observed.Lots[0].AbandonedFrom != pending.AbandonToken {
		t.Fatal("confirmed abandonment could not be inspected")
	}
}
