package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"time"

	"github.com/crmf/crmf/internal/agent/managed"
	"github.com/crmf/crmf/internal/agent/setupinput"
	"github.com/google/uuid"
	"golang.org/x/term"
)

func isManaged(command string) bool {
	switch command {
	case "init", "setup-init", "setup-diagnose", "setup-diagnose-capabilities", "managed-profile-check", "pair", "pair-recover", "agent-status", "control-status", "heartbeat-once", "source-clock", "capture-send", "cycle-arm", "cycle-once", "cycle-inspect", "transfer-prepare", "transfer-send", "transfer-reconcile", "transfer-upload-reserved", "transfer-complete", "queue-once", "service":
		return true
	}
	return false
}
func runManaged(ctx context.Context, args []string, out, errOut io.Writer, deps dependencies) int {
	if args[0] == "setup-diagnose-capabilities" {
		if len(args) != 1 {
			return 2
		}
		fmt.Fprintln(out, `{"protocol":"setup-diagnose/v1","identity_created":false}`)
		return 0
	}
	if args[0] == "managed-profile-check" {
		if len(args) != 3 || args[1] != "--profile" || args[2] == "" {
			return 2
		}
		file, e := os.Open(args[2])
		if e != nil {
			return 1
		}
		p, e := managed.ReadProfile(file)
		closed := file.Close()
		if e != nil || closed != nil || p.ExpectedDeviceID == nil || ctx.Err() != nil {
			return 1
		}
		fmt.Fprintln(out, `{"status":"valid_profile"}`)
		return 0
	}
	if args[0] == "service" {
		if len(args) == 5 && args[1] == "--state" && args[2] != "" && args[3] == "--update-trial" {
			trial, e := uuid.Parse(args[4])
			if e != nil || trial == uuid.Nil || trial.String() != args[4] {
				return 2
			}
			return serveWindowsTrial(args[2], trial)
		}
		if len(args) != 3 || args[1] != "--state" || args[2] == "" {
			return 2
		}
		return serveWindows(args[2])
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	root := fs.String("state", "", "")
	var profile, day, id, track, connector, inputMode string
	if args[0] == "setup-init" || args[0] == "setup-diagnose" || args[0] == "pair" {
		fs.StringVar(&inputMode, "setup-input", "", "")
	}
	switch args[0] {
	case "init", "setup-init", "setup-diagnose":
		fs.StringVar(&profile, "profile", "", "")
	case "capture-send", "cycle-arm":
		fs.StringVar(&day, "day", "", "")
		fs.StringVar(&track, "track", "", "")
		fs.StringVar(&connector, "connector", "", "")
	case "transfer-prepare":
		fs.StringVar(&id, "local-id", "", "")
		fs.StringVar(&track, "track", "", "")
		fs.StringVar(&connector, "connector", "", "")
	case "transfer-send", "transfer-reconcile", "transfer-upload-reserved", "transfer-complete":
		fs.StringVar(&id, "local-id", "", "")
	}
	if fs.Parse(args[1:]) != nil || fs.NArg() != 0 || *root == "" || (args[0] == "init" || args[0] == "setup-init" || args[0] == "setup-diagnose") && profile == "" || (args[0] == "capture-send" || args[0] == "cycle-arm") && (day == "" || track == "" || connector == "") || args[0] == "transfer-prepare" && (id == "" || track == "" || connector == "") {
		return 2
	}
	if inputMode != "" && inputMode != "pipe-v1" {
		return 2
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	setupOperation := args[0] == "setup-init" || args[0] == "setup-diagnose"
	failureStep := "setup_secret_input"
	fail := func() int {
		if setupOperation {
			// Fixed local vocabulary only; never format a driver/OS error,
			// password, profile value or pairing code into diagnostics.
			fmt.Fprintln(errOut, "CRMF_SETUP_FAILURE_STEP="+failureStep)
		}
		fmt.Fprintln(errOut, "Operação não confirmada. Preserve configuração, secrets.bin, state.db e spool originais. Consulte o estado; não repita escritas incertas, não reextraia e não repareie automaticamente.")
		return 1
	}
	// Consume/validate the complete pipe before opening any managed state.
	var supplied []byte
	if inputMode != "" {
		if deps.setupInput == nil {
			return 2
		}
		purpose := setupinput.Password
		if args[0] == "pair" {
			purpose = setupinput.PairCode
		}
		var err error
		supplied, err = deps.setupInput(purpose)
		defer clear(supplied)
		if err != nil || ctx.Err() != nil {
			return fail()
		}
	}
	var store *managed.Store
	var e error
	if args[0] == "init" || args[0] == "setup-init" || args[0] == "setup-diagnose" {
		failureStep = "setup_profile"
		file, err := os.Open(profile)
		if err != nil {
			return fail()
		}
		p, err := managed.ReadProfile(file)
		ce := file.Close()
		if err != nil || ce != nil {
			return fail()
		}
		if (args[0] == "setup-init" || args[0] == "setup-diagnose") && p.ExpectedDeviceID == nil {
			return fail()
		}
		failureStep = "setup_secret_input"
		pw := supplied
		if inputMode == "" {
			if deps.password == nil {
				return 2
			}
			pw, err = deps.password()
		}
		if err != nil {
			clear(pw)
			return fail()
		}
		if args[0] == "setup-init" || args[0] == "setup-diagnose" {
			if deps.diagnose == nil {
				clear(pw)
				return 2
			}
			failureStep = "setup_source_diagnosis"
			if _, err = deps.diagnose(ctx, p.Source, pw); err != nil || ctx.Err() != nil {
				clear(pw)
				return fail()
			}
		}
		if args[0] == "setup-diagnose" {
			clear(pw)
			fmt.Fprintln(out, `{"status":"source_diagnosed","identity_created":false,"pairing_called":false}`)
			return 0
		}
		failureStep = "setup_protected_state"
		store, e = managed.Create(ctx, *root, p, pw)
		clear(pw)
		if step := managed.SetupFailureStep(e); step != "" {
			failureStep = step
		}
	} else {
		store, e = managed.Open(ctx, *root)
	}
	if e != nil {
		return fail()
	}
	var result any
	switch args[0] {
	case "init", "setup-init", "agent-status":
		failureStep = "setup_state_readback"
		result, e = store.Status(ctx)
	case "control-status":
		result, e = store.Configuration(ctx, nil)
	case "source-clock":
		result, e = store.SourceClock(ctx, nil)
	case "heartbeat-once":
		result, e = store.Heartbeat(ctx, store.HeartbeatMessage(version, runtime.GOARCH), nil)
	case "pair":
		code := supplied
		var err error
		if inputMode == "" {
			code, err = terminalPairCode()
		}
		if err != nil {
			clear(code)
			_ = store.Close()
			return fail()
		}
		result, e = store.Pair(ctx, string(code), nil)
		clear(code)
	case "pair-recover":
		result, e = store.RecoverPair(ctx, nil)
	case "cycle-arm":
		result, e = store.ArmCycle(ctx, day, track, connector)
	case "cycle-once":
		result, e = store.CycleOnce(ctx, nil)
	case "cycle-inspect":
		result, e = store.InspectCycleProcessing(ctx, nil)
	case "capture-send":
		receipt, err := store.Capture(ctx, day, nil)
		if err != nil {
			e = err
			break
		}
		if _, err = store.Transfer(ctx, receipt.ID, "prepare", track, connector, nil); err != nil {
			e = err
			break
		}
		result, e = store.Transfer(ctx, receipt.ID, "send", "", "", nil)
	case "transfer-prepare":
		result, e = store.Transfer(ctx, id, "prepare", track, connector, nil)
	case "transfer-send":
		result, e = store.Transfer(ctx, id, "send", "", "", nil)
	case "transfer-reconcile":
		result, e = store.Transfer(ctx, id, "reconcile", "", "", nil)
	case "transfer-upload-reserved":
		result, e = store.Transfer(ctx, id, "upload-reserved", "", "", nil)
	case "transfer-complete":
		result, e = store.Transfer(ctx, id, "complete", "", "", nil)
	case "queue-once":
		e = store.QueueOnce(ctx, nil)
		if e == nil {
			result = struct {
				RawOnly            bool `json:"raw_only"`
				DeletionAuthorized bool `json:"deletion_authorized"`
			}{true, false}
		}
	default:
		e = managed.ErrState
	}
	ce := store.Close()
	if e != nil {
		return fail()
	}
	if ce != nil {
		failureStep = "setup_state_close"
		return fail()
	}
	failureStep = "setup_receipt_output"
	if json.NewEncoder(out).Encode(result) != nil {
		return fail()
	}
	return 0
}
func terminalPairCode() ([]byte, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return nil, managed.ErrState
	}
	fmt.Fprint(os.Stderr, "Código de pareamento (sem eco): ")
	b, e := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if len(b) != 8 {
		clear(b)
		return nil, managed.ErrState
	}
	return b, e
}
