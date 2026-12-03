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
)

func installerDatabaseConfiguration(ctx context.Context, root string, plan bootstrap.AgentPlan) (source.Config, error) {
	store, e := bootstrap.Open(ctx, root)
	if e != nil {
		return source.Config{}, e
	}
	cfg, e := store.DatabaseConfiguration(ctx, plan)
	if closeErr := store.Close(); closeErr != nil {
		e = closeErr
	}
	return cfg, e
}

// Explicit read-only diagnostic, not vault provisioning/Advance/actual-account
// acceptance. Only bounded inherited-pipe input; no password in args/env/files.
func managedDatabaseTest(ctx context.Context, args []string, out io.Writer) int {
	fs := flag.NewFlagSet("bootstrap-database-test", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	root := fs.String("state", "", "")
	file := fs.String("plan", "", "")
	input := fs.String("input", "", "")
	if fs.Parse(args) != nil || fs.NArg() != 0 || *root == "" || *file == "" || *input != "pipe-v1" {
		return 2
	}
	raw, e := updaterFile(*file)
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
	info, e := os.Stdin.Stat()
	if e != nil || info.Mode()&os.ModeNamedPipe == 0 {
		return bootstrapResult(out, setupinput.ErrInput)
	}
	password, e := setupinput.Read(os.Stdin, setupinput.Password)
	defer clear(password)
	if e != nil {
		return bootstrapResult(out, e)
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cfg, e := installerDatabaseConfiguration(ctx, *root, plan)
	if e != nil {
		return bootstrapResult(out, e)
	}
	if _, e = source.Diagnose(ctx, cfg, password); e != nil {
		return bootstrapResult(out, bootstrap.ErrState)
	}
	target, _ := plan.Digest()
	result := struct {
		Protocol              string `json:"protocol"`
		TargetSHA256          string `json:"target_sha256"`
		ConnectionVerified    bool   `json:"connection_verified"`
		ActualAccountVerified bool   `json:"actual_account_verified"`
		AgentReady            bool   `json:"agent_ready"`
	}{"installer-database-test/v1", target, true, false, false}
	if json.NewEncoder(out).Encode(result) != nil {
		return 1
	}
	return 0
}
