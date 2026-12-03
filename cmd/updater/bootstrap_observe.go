package main

import (
	"context"
	"encoding/json"
	"flag"
	"io"
	"time"

	"github.com/crmf/crmf/internal/installer/serviceproof"
	"github.com/google/uuid"
)

// Internal graphical-controller interface. The plan is bounded public metadata,
// not a secret profile. No bootstrap state/lease/identity is opened, and no
// result resolves an effect or authorizes a service operation automatically.
func observeBootstrapService(ctx context.Context, args []string, out io.Writer) int {
	fs := flag.NewFlagSet("bootstrap-service-observe", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	planFile := fs.String("plan", "", "")
	original := fs.String("effect-id", "", "")
	if fs.Parse(args) != nil || fs.NArg() != 0 || *planFile == "" {
		return 2
	}
	id, e := uuid.Parse(*original)
	if e != nil || id == uuid.Nil || id.String() != *original {
		return 2
	}
	raw, e := updaterFile(*planFile)
	if e != nil {
		return bootstrapResult(out, e)
	}
	plan, e := serviceproof.DecodePlan(raw)
	if e != nil {
		return bootstrapResult(out, e)
	}
	// Context checked between bounded native reads; it cannot forcibly cancel
	// a synchronous Win32 RPC. The UI must perform observation off its UI thread.
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	observation, e := serviceproof.Observe(ctx, id, plan)
	if e != nil {
		return bootstrapResult(out, e)
	}
	if _, e = observation.DigestFor(id, plan); e != nil {
		return bootstrapResult(out, e)
	}
	if json.NewEncoder(out).Encode(observation) != nil {
		return 1
	}
	return 0
}
