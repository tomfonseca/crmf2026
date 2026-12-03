package main

import (
	"context"
	"encoding/json"
	"flag"
	"io"
	"os"
	"runtime"
	"time"

	"github.com/crmf/crmf/internal/agent/setupinput"
	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/updater/bootstrap"
	"github.com/google/uuid"
)

// Internal trusted-worker interface: only the DATABASE password crosses stdin.
// The ORIGINAL key stays in the updater process; no key/code/token import flags.
func managedAgentAdoption(ctx context.Context, action string, args []string, out io.Writer) int {
	fs := flag.NewFlagSet(action, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	root := fs.String("state", "", "")
	planFile := fs.String("plan", "", "")
	effect := fs.String("effect-id", "", "")
	var input *string
	if action == "bootstrap-agent-adopt" {
		input = fs.String("input", "", "")
	}
	if fs.Parse(args) != nil || fs.NArg() != 0 || *root == "" || *planFile == "" || (input != nil && *input != "pipe-v1") {
		return 2
	}
	id, e := uuid.Parse(*effect)
	if e != nil || id == uuid.Nil || id.String() != *effect {
		return 2
	}
	raw, e := updaterFile(*planFile)
	if e != nil {
		return bootstrapResult(out, e)
	}
	plan, e := bootstrap.DecodeAgentPlan(raw)
	if e != nil {
		return bootstrapResult(out, e)
	}
	if runtime.GOOS != "windows" {
		return bootstrapResult(out, bootstrap.ErrState)
	}
	var password []byte
	if input != nil {
		info, e := os.Stdin.Stat()
		if e != nil || info.Mode()&os.ModeNamedPipe == 0 {
			return bootstrapResult(out, setupinput.ErrInput)
		}
		password, e = setupinput.Read(os.Stdin, setupinput.Password)
		defer clear(password)
		if e != nil {
			return bootstrapResult(out, e)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	// Re-test the SAME password/profile immediately before protection; an edit
	// after the separate test button cannot persist untested credentials. Close
	// the bootstrap lease before network I/O; reacquisition revalidates the intent.
	if input != nil {
		cfg, e := installerDatabaseConfiguration(ctx, *root, plan)
		if e != nil {
			return bootstrapResult(out, e)
		}
		if _, e = source.Diagnose(ctx, cfg, password); e != nil {
			return bootstrapResult(out, bootstrap.ErrState)
		}
	}
	store, e := bootstrap.Open(ctx, *root)
	if e != nil {
		return bootstrapResult(out, e)
	}
	var observation bootstrap.AdoptionObservation
	if input != nil {
		observation, e = store.AdoptAgent(ctx, id, plan, password)
	} else {
		observation, e = store.ObserveAgent(ctx, id, plan)
	}
	if closeErr := store.Close(); closeErr != nil {
		e = closeErr
	}
	if e != nil {
		return bootstrapResult(out, e)
	}
	if json.NewEncoder(out).Encode(observation) != nil {
		return 1
	}
	return 0
}
