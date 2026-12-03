package main

import (
	"context"
	"encoding/json"
	"flag"
	"io"
	"runtime"
	"time"

	"github.com/crmf/crmf/internal/installer/serviceproof"
	"github.com/crmf/crmf/internal/updater/bootstrap"
)

// Internal public-plan interfaces. Not an end-user JSON journey. Secret, shell,
// origin override and effect replay selectors are deliberately absent.
func managedJourneyPlans(ctx context.Context, action string, args []string, out io.Writer) int {
	fs := flag.NewFlagSet(action, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	root := fs.String("state", "", "")
	file := fs.String("plan", "", "")
	if fs.Parse(args) != nil || fs.NArg() != 0 || *root == "" || *file == "" {
		return 2
	}
	raw, e := updaterFile(*file)
	if e != nil {
		return bootstrapResult(out, e)
	}
	var updater serviceproof.Plan
	var agent bootstrap.AgentPlan
	var work bootstrap.ServiceWorkPlan
	switch action {
	case "bootstrap-plan-bind-updater":
		updater, e = serviceproof.DecodePlan(raw)
	case "bootstrap-plan-bind-agent":
		agent, e = bootstrap.DecodeAgentPlan(raw)
	case "bootstrap-plan-bind-agent-service":
		work, e = bootstrap.DecodeServiceWorkPlan(raw)
		if e == nil && work.Kind != bootstrap.RegisterAgent {
			e = bootstrap.ErrState
		}
	default:
		return 2
	}
	if e != nil {
		return bootstrapResult(out, e)
	}
	if runtime.GOOS != "windows" {
		return bootstrapResult(out, bootstrap.ErrState)
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	store, e := bootstrap.Open(ctx, *root)
	if e != nil {
		return bootstrapResult(out, e)
	}
	switch action {
	case "bootstrap-plan-bind-updater":
		e = store.BindUpdaterPlan(ctx, updater)
	case "bootstrap-plan-bind-agent":
		e = store.BindAgentPlan(ctx, agent)
	case "bootstrap-plan-bind-agent-service":
		var original bootstrap.Inspection
		original, e = store.Inspect(ctx)
		if e == nil {
			if original.JourneyPlans == nil || original.JourneyPlans.Agent == nil {
				e = bootstrap.ErrState
			} else {
				expected, ee := original.JourneyPlans.Agent.Digest()
				supplied, se := work.Agent.Digest()
				if ee != nil || se != nil || expected != supplied {
					e = bootstrap.ErrState
				} else {
					e = store.BindAgentServicePlan(ctx, work.Service, work.Version)
				}
			}
		}
	}
	var result bootstrap.Inspection
	if e == nil {
		result, e = store.Inspect(ctx)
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
