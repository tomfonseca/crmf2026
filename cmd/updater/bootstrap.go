package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"runtime"
	"time"

	"github.com/crmf/crmf/internal/agent/inventory"
	"github.com/crmf/crmf/internal/agent/setupinput"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/updater/bootstrap"
	"github.com/google/uuid"
)

func bootstrapAction(action string) bool {
	switch action {
	case "bootstrap-journey-step", "bootstrap-plan-bind-updater", "bootstrap-plan-bind-agent", "bootstrap-plan-bind-agent-service", "bootstrap-service-register", "bootstrap-service-start", "bootstrap-service-reconcile", "bootstrap-agent-readiness", "bootstrap-database-test", "bootstrap-agent-adopt", "bootstrap-agent-observe", "bootstrap-effect-claim", "bootstrap-service-observe", "bootstrap-prevalidate", "bootstrap-capabilities", "bootstrap-init", "bootstrap-status", "bootstrap-pair", "bootstrap-recover-pair", "bootstrap-heartbeat", "bootstrap-effect-intent", "bootstrap-effect-resolve", "bootstrap-advance", "bootstrap-interrupt", "bootstrap-resume":
		return true
	}
	return false
}

// Installer-facing operations, not a substitute installer. In particular there
// is no --code/password flag, interactive shell command or database profile.
func managedBootstrap(ctx context.Context, action string, args []string, out io.Writer) int {
	if action == "bootstrap-journey-step" {
		return managedJourneyStep(ctx, args, out)
	}
	if action == "bootstrap-capabilities" {
		if len(args) != 0 {
			return 2
		}
		if _, e := io.WriteString(out, "{\"bootstrap\":\"v1\",\"prevalidation_protocol\":\"installer-preflight/v1\",\"pair_input\":\"pipe-v1\",\"heartbeat_protocol\":\"updater-heartbeat/v1\",\"central_contract_required\":true,\"native_effect_journal\":\"v1\",\"durable_public_plans\":\"installer-plans/v1\",\"native_effect_dispatch\":\"v1\",\"agent_identity_adoption\":\"in-process-v1\",\"database_test\":\"pipe-v1\",\"native_service_observation\":\"v1\",\"native_service_dispatch\":\"v1\",\"agent_readiness\":\"startup-confirmation-v1\",\"service_account\":\"LocalSystem\",\"automatic_agent_control\":false}\n"); e != nil {
			return 1
		}
		return 0
	}
	if action == "bootstrap-plan-bind-updater" || action == "bootstrap-plan-bind-agent" || action == "bootstrap-plan-bind-agent-service" {
		return managedJourneyPlans(ctx, action, args, out)
	}
	if action == "bootstrap-service-register" || action == "bootstrap-service-start" || action == "bootstrap-service-reconcile" || action == "bootstrap-agent-readiness" {
		return managedServiceWork(ctx, action, args, out)
	}
	if action == "bootstrap-database-test" {
		return managedDatabaseTest(ctx, args, out)
	}
	if action == "bootstrap-prevalidate" {
		return prevalidateBootstrap(ctx, args, out)
	}
	if action == "bootstrap-service-observe" {
		return observeBootstrapService(ctx, args, out)
	}
	if action == "bootstrap-agent-adopt" || action == "bootstrap-agent-observe" {
		return managedAgentAdoption(ctx, action, args, out)
	}
	fs := flag.NewFlagSet(action, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	root := fs.String("state", "", "")
	var profile, input, expected, next *string
	var effectKind, targetDigest, effectID, outcome, evidenceDigest *string
	if action == "bootstrap-effect-intent" {
		effectKind = fs.String("kind", "", "")
		targetDigest = fs.String("target-sha256", "", "")
	}
	if action == "bootstrap-effect-claim" {
		effectID = fs.String("effect-id", "", "")
		targetDigest = fs.String("target-sha256", "", "")
	}
	if action == "bootstrap-effect-resolve" {
		effectID = fs.String("effect-id", "", "")
		outcome = fs.String("outcome", "", "")
		evidenceDigest = fs.String("evidence-sha256", "", "")
	}
	if action == "bootstrap-init" {
		profile = fs.String("profile", "", "")
	}
	if action == "bootstrap-pair" {
		input = fs.String("input", "", "")
	}
	if action == "bootstrap-advance" {
		expected = fs.String("expected-stage", "", "")
		next = fs.String("next-stage", "", "")
	}
	if !bootstrapAction(action) || fs.Parse(args) != nil || fs.NArg() != 0 || *root == "" || profile != nil && *profile == "" || input != nil && *input != "pipe-v1" || expected != nil && (*expected == "" || *next == "") {
		return 2
	}
	var originalEffect uuid.UUID
	if effectKind != nil && (!bootstrap.EffectKind(*effectKind).Valid() || !bootstrap.CanonicalEffectDigest(*targetDigest)) {
		return 2
	}
	if effectID != nil {
		var err error
		originalEffect, err = uuid.Parse(*effectID)
		if err != nil || originalEffect == uuid.Nil || originalEffect.String() != *effectID || (action == "bootstrap-effect-resolve" && ((*outcome != "confirmed" && *outcome != "not_applied") || !bootstrap.CanonicalEffectDigest(*evidenceDigest))) || (action == "bootstrap-effect-claim" && !bootstrap.CanonicalEffectDigest(*targetDigest)) {
			return 2
		}
	}
	if runtime.GOOS != "windows" {
		return 1
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var secret []byte
	if input != nil {
		// Inherited anonymous/named pipe only, exactly one bounded frame and EOF.
		// GUI owns input collection; never an argument, environment or profile field.
		info, e := os.Stdin.Stat()
		if e != nil || info.Mode()&os.ModeNamedPipe == 0 {
			return 1
		}
		secret, e = setupinput.Read(os.Stdin, setupinput.PairCode)
		defer clear(secret)
		if e != nil {
			return 1
		}
	}
	var store *bootstrap.Store
	var e error
	if profile != nil {
		raw, re := updaterFile(*profile)
		if re != nil {
			return 1
		}
		p, re := bootstrap.DecodeProfile(raw)
		if re != nil {
			return 1
		}
		store, e = bootstrap.Create(ctx, *root, p)
	} else {
		store, e = bootstrap.Open(ctx, *root)
	}
	if e != nil {
		return bootstrapResult(out, e)
	}
	switch action {
	case "bootstrap-init", "bootstrap-status":
	case "bootstrap-pair":
		_, e = store.Pair(ctx, string(secret), nil)
	case "bootstrap-recover-pair":
		_, e = store.RecoverPair(ctx, nil)
	case "bootstrap-heartbeat":
		var central *bootstrap.Central
		central, e = bootstrap.NewCentral(store.Profile(), nil)
		if e == nil {
			_, e = store.Report(ctx, version, inventory.Collect(), central)
			central.Close()
		}
	case "bootstrap-effect-intent":
		_, e = store.BeginEffect(ctx, bootstrap.EffectKind(*effectKind), *targetDigest)
	case "bootstrap-effect-claim":
		_, e = store.ClaimEffect(ctx, originalEffect, *targetDigest)
	case "bootstrap-effect-resolve":
		e = store.ResolveEffect(ctx, originalEffect, *outcome, *evidenceDigest)
	case "bootstrap-advance":
		_, e = store.Advance(ctx, bootstrap.Stage(*expected), bootstrap.Stage(*next))
	case "bootstrap-interrupt":
		_, e = store.Interrupt(ctx, true)
	case "bootstrap-resume":
		_, e = store.Interrupt(ctx, false)
	}
	var status bootstrap.Inspection
	if e == nil {
		status, e = store.Inspect(ctx)
	}
	if ce := store.Close(); ce != nil {
		e = ce
	}
	if e != nil {
		return bootstrapResult(out, e)
	}
	if json.NewEncoder(out).Encode(status) != nil {
		return 1
	}
	return 0
}

// Stateless code validation deliberately precedes any state/key creation.
func prevalidateBootstrap(ctx context.Context, args []string, out io.Writer) int {
	fs := flag.NewFlagSet("bootstrap-prevalidate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	origin := fs.String("origin", "", "")
	input := fs.String("input", "", "")
	if fs.Parse(args) != nil || fs.NArg() != 0 || *origin == "" || *input != "pipe-v1" {
		return 2
	}
	client, e := deviceclient.New(deviceclient.Config{Origin: *origin})
	if e != nil {
		return 2
	}
	defer client.Close()
	info, e := os.Stdin.Stat()
	if e != nil || info.Mode()&os.ModeNamedPipe == 0 {
		return 1
	}
	secret, e := setupinput.Read(os.Stdin, setupinput.PairCode)
	defer clear(secret)
	if e != nil {
		return 1
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	destination, e := client.PrevalidateInstallation(ctx, string(secret))
	if e != nil {
		return bootstrapResult(out, e)
	}
	if json.NewEncoder(out).Encode(destination) != nil {
		return 1
	}
	return 0
}

func bootstrapResult(out io.Writer, e error) int {
	reason := "unconfirmed"
	code := 1
	switch {
	case errors.Is(e, bootstrap.ErrBusy):
		reason = "busy_no_effect"
		code = 3
	case errors.Is(e, bootstrap.ErrUnsupported):
		reason = "central_contract_unavailable"
	case errors.Is(e, bootstrap.ErrNotReceived):
		reason = "original_observation_not_received"
	}
	if json.NewEncoder(out).Encode(struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}{"blocked", reason}) != nil {
		return 1
	}
	return code
}
