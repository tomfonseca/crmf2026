// Native journey entry in source, separate from the historical LAB inspector.
// Embedded bytes only. Native UAC retains the original distribution and binds
// both kernel pipe peers/file identity and a QUERY-only original process scope.
// Empty source publisher still refuses before UAC/filesystem or installation.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/crmf/crmf/internal/setupbundle"
	"github.com/crmf/crmf/internal/setupelevation"
	"github.com/crmf/crmf/internal/setupstage"
)

var payload fs.FS
var pins []setupbundle.Entry

type stagedLease interface {
	Run(context.Context) error
	Wait(context.Context) error
	Close() error
}
type stageAction func(context.Context, fs.FS, []setupbundle.Entry) (stagedLease, error)
type outcome struct {
	code               int
	hold               bool
	original           any
	requirements, busy bool
}

func nativeRecover(ctx context.Context, source fs.FS, pins []setupbundle.Entry) (stagedLease, error) {
	l, e := setupstage.RecoverPrepared(ctx, source, pins)
	if l == nil {
		return nil, e
	}
	return l, e
}
func nativePrepare(ctx context.Context, source fs.FS, pins []setupbundle.Entry) (stagedLease, error) {
	l, e := setupstage.Prepare(ctx, source, pins)
	if l == nil {
		return nil, e
	}
	return l, e
}

func execute(source fs.FS, pins []setupbundle.Entry, recover, prepare stageAction) outcome {
	ctx := context.Background() // cancellation never abandons this original child
	original, err := recover(ctx, source, pins)
	if err == setupstage.ErrNoOriginal && original == nil {
		original, err = prepare(ctx, source, pins)
	}
	if err != nil || original == nil {
		if original != nil {
			return settle(original, err, false)
		}
		return outcome{code: 1}
	}
	runErr := original.Run(ctx)
	return settle(original, runErr, true)
}

// The admitted guardian preserves an explicit pause or known UI failure with
// POSITIVE original native tree quiescence, never an unknown native lifetime.
// Another admitted invocation can request Next, never replay Run on old lease.
func executeInteractive(source fs.FS, pins []setupbundle.Entry, coordinator *setupelevation.Coordinator) outcome {
	ctx := context.Background()
	original, err := nativeRecover(ctx, source, pins)
	if err == setupstage.ErrNoOriginal && original == nil {
		original, err = nativePrepare(ctx, source, pins)
	}
	if err != nil || original == nil {
		if original != nil {
			return settle(original, err, false)
		}
		return outcome{code: 1}
	}
	current, ok := original.(*setupstage.Lease)
	if !ok {
		return settle(original, setupstage.ErrStage, false)
	}
	for {
		runErr := current.RunContinuable(ctx)
		reconcile := current.ReconciliationAvailable()
		if runErr != nil && !reconcile {
			return settle(current, runErr, true)
		}
		if !current.Paused() && !reconcile {
			return settle(current, nil, true)
		}
		if reconcile {
			noticeReconciliation()
		}
		if coordinator.WaitResume(ctx) != nil {
			return outcome{code: 1, hold: true, original: current}
		}
		next, err := current.Next(ctx)
		if err != nil {
			return outcome{code: 1, hold: true, original: current}
		}
		current = next
	}
}
func settle(original stagedLease, runErr error, attempted bool) outcome {
	closeErr := original.Close()
	if closeErr == setupstage.ErrActive && attempted {
		waitErr := original.Wait(context.Background()) // SAME original, no Run/relaunch
		if runErr == nil {
			runErr = waitErr
		}
		closeErr = original.Close()
	}
	if closeErr != nil {
		return outcome{code: 1, hold: true, original: original}
	}
	if runErr != nil {
		return outcome{code: 1}
	}
	return outcome{}
}
func run(args []string, out, diagnostic io.Writer) outcome {
	if len(args) == 1 && args[0] == "--inspect-bundle" {
		report, err := setupbundle.Verify(payload, pins)
		if err != nil {
			return outcome{code: 1}
		}
		result := struct {
			setupbundle.Report
			NativeStagePathLinked bool `json:"native_stage_path_linked"`
			ElevationImplemented  bool `json:"elevation_implemented"`
			OperationalApproved   bool `json:"operational_approved"`
		}{Report: report, NativeStagePathLinked: true, ElevationImplemented: true}
		if json.NewEncoder(out).Encode(result) != nil {
			return outcome{code: 1}
		}
		return outcome{}
	}
	if len(args) > 1 || len(args) == 1 && !strings.HasPrefix(args[0], "--elevated-session=") {
		return outcome{code: 2}
	}
	gate, err := setupelevation.Enter(context.Background(), args)
	if err != nil {
		_, _ = fmt.Fprintln(diagnostic, "Elevação ou origem não confirmada; preserve o instalador original.")
		if gate != nil && gate.Hold {
			return outcome{code: 1, hold: true, original: gate}
		}
		return outcome{code: 1, requirements: err == setupelevation.ErrRequirements}
	}
	result := outcome{code: int(gate.ExitCode)}
	if gate.RunHere {
		coordinator, forwarded, coordErr := gate.Coordinator(context.Background())
		if coordErr != nil {
			result = outcome{code: 1, busy: coordErr == setupelevation.ErrAlreadyRunning}
			if result.busy {
				result.code = 0
			}
		} else if !forwarded {
			result = executeInteractive(payload, pins, coordinator)
		}
		if coordinator != nil && coordinator.Close() != nil {
			result = outcome{code: 1, hold: true, original: []any{result.original, coordinator}}
		}
	}
	if result.hold {
		gate.Preserve()
		result.original = []any{result.original, gate}
	} else if gate.Close() != nil {
		result = outcome{code: 1, hold: true, original: gate}
	}
	if result.code != 0 {
		_, _ = fmt.Fprintln(diagnostic, "Instalação não confirmada; preserve o pacote e a tentativa originais. Não repita efeitos incertos.")
	}
	return result
}
func main() {
	result := run(os.Args[1:], os.Stdout, os.Stderr)
	if result.requirements {
		noticeRequirements()
	} else if result.busy {
		noticeBusy()
	} else if result.hold || result.code != 0 && len(os.Args) == 1 {
		notice(result.hold)
	}
	if result.hold {
		// Unknown original lifetime/close must not let main exit and release guards.
		// No repeated wait/start, forced kill, reboot or automatic recovery.
		for {
			time.Sleep(time.Hour)
			runtime.KeepAlive(result.original)
		}
	}
	os.Exit(result.code)
}
