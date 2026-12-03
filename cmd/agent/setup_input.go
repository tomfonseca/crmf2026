package main

import (
	"fmt"
	"io"
	"os"

	"github.com/crmf/crmf/internal/agent/setupinput"
)

func inheritedSetupInput(purpose byte) ([]byte, error) {
	// The privileged caller already has CLI authority. This is transport, not an
	// authentication bypass. Files, consoles and environment input are refused.
	info, err := os.Stdin.Stat()
	if err != nil || info.Mode()&os.ModeNamedPipe == 0 {
		return nil, setupinput.ErrInput
	}
	return setupinput.Read(os.Stdin, purpose)
}

func setupInputCommand(args []string, out io.Writer, deps dependencies) int {
	if len(args) == 1 && args[0] == "setup-input-capabilities" {
		_, err := fmt.Fprintln(out, `{"protocol":"pipe-v1","password_max_bytes":1024,"pair_code_bytes":8}`)
		if err != nil {
			return 1
		}
		return 0
	}
	// Non-operational contract probe: no profile/state arguments or store access.
	if len(args) != 3 || args[0] != "setup-input-check" || args[1] != "--purpose" || deps.setupInput == nil {
		return 2
	}
	purpose := setupinput.Password
	if args[2] == "pair" {
		purpose = setupinput.PairCode
	} else if args[2] != "configure" {
		return 2
	}
	secret, err := deps.setupInput(purpose)
	defer clear(secret)
	if err != nil {
		return 1
	}
	if _, err := fmt.Fprintln(out, `{"status":"valid_setup_input"}`); err != nil {
		return 1
	}
	return 0
}
