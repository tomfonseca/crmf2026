package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/installer/journey"
	"github.com/crmf/crmf/internal/installer/journeywire"
	"github.com/crmf/crmf/internal/setuppublisher"
	"io"
	"os"
	"time"
)

// One GUI action, exactly one framed request. No shell, account/command/root
// overrides, retry flag or plaintext credential selector. Package plan is public
// metadata extracted/sealed under the admitted host's protected stage guards.
func managedJourneyStep(ctx context.Context, args []string, out io.Writer) (code int) {
	fs := flag.NewFlagSet("bootstrap-journey-step", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	path := fs.String("package", "", "")
	if len(args) != 2 || args[0] != "--package" || fs.Parse(args) != nil || fs.NArg() != 0 || *path == "" {
		return 2
	}
	admission, e := setuppublisher.AdmitSelf(ctx)
	if e != nil {
		return 1
	}
	defer func() {
		if admission.Close() != nil {
			code = 1
		}
	}()
	parents, e := privatefs.AcquireParents(*path)
	if e != nil {
		return 1
	}
	defer func() {
		if parents.Close() != nil {
			code = 1
		}
	}()
	if privatefs.CheckSystem(*path) != nil || journey.CheckPackageFile(*path)!=nil {
		return 1
	}
	f, e := os.Open(*path)
	if e != nil {
		return 1
	}
	raw, e := io.ReadAll(io.LimitReader(f, 8193))
	ce := f.Close()
	if e != nil || ce != nil || len(raw) > 8192 {
		return 1
	}
	var config journey.Config
	if json.Unmarshal(raw, &config) != nil {
		return 1
	}
	canonical, e := json.Marshal(config)
	var compact bytes.Buffer
	if e != nil || json.Compact(&compact, raw) != nil || !bytes.Equal(canonical, compact.Bytes()) || config.ValidateNative() != nil {
		return 1
	}
	input, e := os.Stdin.Stat()
	if e != nil || input.Mode()&os.ModeNamedPipe == 0 {
		return 1
	}
	request, secret, e := journeywire.Read(os.Stdin)
	defer clear(secret)
	if e != nil {
		return 1
	}
	engine, e := journey.New(config)
	if e != nil {
		return 1
	}
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	var snapshot journeywire.Snapshot
	if request.Operation == journeywire.Inspect {
		// Fresh checks are query-only. If anything exists, engine must acquire the
		// separate ORIGINAL actor lease and inspect, never infer quiescence by absence.
		snapshot, e = engine.Fresh()
		if e == nil {
			return journeyResult(out, snapshot)
		}
	}
	snapshot, e = engine.Run(ctx, request, secret)
	if e != nil {
		return 1
	}
	return journeyResult(out, snapshot)
}
func journeyResult(out io.Writer, s journeywire.Snapshot) int {
	// Only successful synchronous execution + original actor acquisition/fresh
	// proof reach here. Parent must ALSO verify this worker's native handle exit.
	s.OriginalActorsQuiescent = true
	if journeywire.Write(out, s) != nil {
		return 1
	}
	return 0
}
