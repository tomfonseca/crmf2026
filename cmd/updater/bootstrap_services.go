package main

import (
	"context"
	"encoding/json"
	"flag"
	"io"
	"runtime"
	"time"

	"github.com/crmf/crmf/internal/updater/bootstrap"
	"github.com/google/uuid"
)

// Only fixed catalog actions. No install path/account/command selector separate
// from the original public plan. Native calls still enforce publisher admission
// and consume the original intent internally; never pre-claim then retry here.
func managedServiceWork(ctx context.Context, action string, args []string, out io.Writer) int {
	fs := flag.NewFlagSet(action, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	root := fs.String("state", "", "")
	file := fs.String("plan", "", "")
	effect := fs.String("effect-id", "", "")
	if fs.Parse(args) != nil || fs.NArg() != 0 || *root == "" || *file == "" {
		return 2
	}
	id, e := uuid.Parse(*effect)
	if e != nil || id == uuid.Nil || id.String() != *effect {
		return 2
	}
	raw, e := updaterFile(*file)
	if e != nil {
		return bootstrapResult(out, e)
	}
	plan, e := bootstrap.DecodeServiceWorkPlan(raw)
	if e != nil {
		return bootstrapResult(out, e)
	}
	start := plan.Kind == bootstrap.StartUpdater || plan.Kind == bootstrap.StartAgent
	if action == "bootstrap-service-register" && start || action == "bootstrap-service-start" && !start || action == "bootstrap-agent-readiness" && plan.Kind != bootstrap.StartAgent {
		return 2
	}
	if runtime.GOOS != "windows" {
		return bootstrapResult(out, bootstrap.ErrState)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	store, e := bootstrap.Open(ctx, *root)
	if e != nil {
		return bootstrapResult(out, e)
	}
	var result any
	switch action {
	case "bootstrap-service-register":
		e = store.RegisterService(ctx, id, plan.Service, plan.Agent)
	case "bootstrap-service-start":
		e = store.StartService(ctx, id, plan.Service, plan.Agent)
	case "bootstrap-service-reconcile":
	case "bootstrap-agent-readiness":
		result, e = store.AgentReadiness(ctx, id, plan.Service, *plan.Agent, plan.Version)
	default:
		e = bootstrap.ErrState
	}
	if e == nil && action != "bootstrap-agent-readiness" {
		result, e = store.ObserveService(ctx, id, plan.Service, plan.Agent, start)
	}
	if closeErr := store.Close(); closeErr != nil {
		e = closeErr
	}
	if e != nil {
		return bootstrapResult(out, e)
	}
	if json.NewEncoder(out).Encode(result) != nil {
		return 1
	}
	return 0
}
